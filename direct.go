package snapsave

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/grepfruitx/snapmedia-downloader/internal/parser"
)

const (
	defaultDirectTimeout = 15 * time.Second
	maxDirectPage        = 16 << 20
	maxDirectRedirects   = 5
)

var (
	errDirectUnsupported = errors.New("direct: link is not a supported post")
	errPageMissing       = errors.New("direct: page does not exist")

	instagramCodeRe = regexp.MustCompile(`^/(?:[^/]+/)?(?:p|reel|reels|tv)/([A-Za-z0-9_-]+)`)
	instagramPathRe = regexp.MustCompile(`^/share/(?:(?:p|reel)/)?[A-Za-z0-9_-]+/?$`)
	threadsPathRe   = regexp.MustCompile(`^/@[^/]+/post/([A-Za-z0-9_-]+)`)
	facebookVideoRe = regexp.MustCompile(`/(?:reel|videos)/(?:[^/]+/)?(\d+)`)

	directTransport http.RoundTripper
)

// DownloadDirect reads a post from the platform's own page, with no
// third-party service in between. It supports Instagram posts and reels,
// Threads posts and Facebook videos; stories and closed posts are not served.
// A Threads text post succeeds with a Description and no Media.
func DownloadDirect(ctx context.Context, rawURL string, opts *Options) *Response {
	o := resolveOptions(opts)
	if o.Timeout <= 0 {
		o.Timeout = defaultDirectTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()

	result, err := fetchDirect(ctx, rawURL, o)
	if err != nil {
		return &Response{Message: err.Error()}
	}
	return &Response{Success: true, Data: toData(result)}
}

func fetchDirect(ctx context.Context, rawURL string, o Options) (*parser.Result, error) {
	link, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	switch {
	case onDomain(link, "instagram.com"):
		return directInstagram(ctx, link, o)
	case onDomain(link, "threads.com", "threads.net"):
		m := threadsPathRe.FindStringSubmatch(link.Path)
		if m == nil {
			return nil, errDirectUnsupported
		}
		page, _, err := directPage(ctx, "https://www.threads.com"+m[0], o, "threads.com", "threads.net")
		if err != nil {
			return nil, err
		}
		return parser.ParseThreadsPage(page, m[1])
	case onDomain(link, "facebook.com", "fb.watch"):
		page, final, err := directPage(ctx, rawURL, o, "facebook.com", "fb.watch")
		if err != nil {
			return nil, err
		}
		id := facebookVideoID(final)
		if id == "" {
			return nil, errDirectUnsupported
		}
		return parser.ParseFacebookPage(page, id)
	}
	return nil, errDirectUnsupported
}

func directInstagram(ctx context.Context, link *url.URL, o Options) (*parser.Result, error) {
	m := instagramCodeRe.FindStringSubmatch(link.Path)
	if m == nil || strings.HasPrefix(link.Path, "/share/") {
		if !instagramPathRe.MatchString(link.Path) {
			return nil, errDirectUnsupported
		}
		_, final, err := directPage(ctx, link.String(), o, "instagram.com")
		if err != nil {
			return nil, err
		}
		if m = instagramCodeRe.FindStringSubmatch(final.Path); m == nil || strings.HasPrefix(final.Path, "/share/") {
			return nil, errDirectUnsupported
		}
	}
	page, _, err := directPage(ctx, "https://www.instagram.com/p/"+m[1]+"/", o, "instagram.com")
	if err != nil {
		return nil, err
	}
	return parser.ParseInstagramPage(page, m[1])
}

func facebookVideoID(u *url.URL) string {
	if m := facebookVideoRe.FindStringSubmatch(u.Path); m != nil {
		return m[1]
	}
	if strings.Trim(u.Path, "/") == "watch" {
		return u.Query().Get("v")
	}
	return ""
}

func onDomain(u *url.URL, domains ...string) bool {
	host := strings.ToLower(u.Hostname())
	return (u.Scheme == "https" || u.Scheme == "http") && slices.ContainsFunc(domains, func(d string) bool {
		return host == d || strings.HasSuffix(host, "."+d)
	})
}

// directPage loads a page the way a browser navigation does and follows
// redirects only within the given domains.
func directPage(ctx context.Context, target string, o Options, domains ...string) (string, *url.URL, error) {
	client, err := directClient(o)
	if err != nil {
		return "", nil, err
	}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxDirectRedirects || !onDomain(req.URL, domains...) {
			return fmt.Errorf("redirect to %s refused", req.URL.Hostname())
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", nil, err
	}
	for name, value := range map[string]string{
		"User-Agent":     o.UserAgent,
		"Accept":         "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
		"Sec-Fetch-Dest": "document",
		"Sec-Fetch-Mode": "navigate",
		"Sec-Fetch-Site": "same-origin",
	} {
		req.Header.Set(name, value)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("direct: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return "", nil, errPageMissing
	}
	if resp.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf("direct: unexpected status %d from %s", resp.StatusCode, resp.Request.URL.Hostname())
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDirectPage))
	if err != nil {
		return "", nil, fmt.Errorf("direct: %w", err)
	}
	return string(body), resp.Request.URL, nil
}

func directClient(o Options) (*http.Client, error) {
	if o.Proxy == "" {
		return &http.Client{Transport: directTransport}, nil
	}
	proxy, err := url.Parse(o.Proxy)
	if err != nil {
		return nil, err
	}
	return &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}}, nil
}
