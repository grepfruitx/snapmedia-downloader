package snapsave

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/grepfruitx/snapmedia-downloader/internal/parser"
)

const instagramWebAppID = "936619743392459"

// ErrInstagramSession means Instagram did not accept the session: it expired,
// was logged out, needs a check in the app, or is being rate limited.
var ErrInstagramSession = errors.New("instagram session was not accepted")

var (
	errStoryNotFound = errors.New("instagram: no such story")
	errStoryPrivate  = errors.New("instagram: profile is private")

	storyPathRe     = regexp.MustCompile(`^/stories/([A-Za-z0-9._]+)(?:/(\d+))?/?$`)
	highlightPathRe = regexp.MustCompile(`^/s/([A-Za-z0-9_=-]+)/?$`)
	highlightIDRe   = regexp.MustCompile(`^highlight:\d+$`)

	instagramSiteURL = "https://www.instagram.com"
)

// DownloadInstagramStories reads public stories and highlights with the
// sessionid cookie of a signed-in Instagram account; Instagram does not show
// them to signed-out visitors. One link costs one signed-in request, or two when
// Instagram hides the profile from signed-out visitors. Private profiles are refused even when the
// account follows them. The returned error is non-nil only for
// ErrInstagramSession, so that callers can stop using the session.
func DownloadInstagramStories(ctx context.Context, rawURL, sessionID string, opts *Options) (*Response, error) {
	o := resolveOptions(opts)
	if o.Timeout <= 0 {
		o.Timeout = defaultDirectTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()

	result, err := fetchStories(ctx, rawURL, sessionID, o)
	if err == nil {
		return &Response{Success: true, Data: toData(result)}, nil
	}
	resp := &Response{
		Message:  err.Error(),
		Private:  errors.Is(err, errStoryPrivate),
		NotFound: errors.Is(err, errStoryNotFound),
	}
	if errors.Is(err, ErrInstagramSession) {
		return resp, err
	}
	return resp, nil
}

func fetchStories(ctx context.Context, rawURL, sessionID string, o Options) (*parser.Result, error) {
	link, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if !onDomain(link, "instagram.com") {
		return nil, errDirectUnsupported
	}
	if instagramPathRe.MatchString(link.Path) {
		if _, link, err = directPage(ctx, rawURL, o, "instagram.com"); err != nil {
			return nil, err
		}
	}
	reel, username, item := storyTarget(link.Path)
	if reel == "" && username == "" {
		return nil, errDirectUnsupported
	}

	if reel == "" {
		storyPage := instagramSiteURL + "/stories/" + username + "/"
		page, final, err := directPage(ctx, storyPage, o, "instagram.com")
		if errors.Is(err, errPageMissing) {
			return nil, errStoryNotFound
		}
		if err != nil {
			return nil, err
		}
		if strings.HasPrefix(final.Path, "/accounts/login") {
			signedIn, err := instagramGet(ctx, storyPage, sessionID, o)
			if err != nil {
				return nil, err
			}
			page = string(signedIn)
		}
		id, private := parser.ParseInstagramUser(page, username)
		if private {
			return nil, errStoryPrivate
		}
		if id == "" {
			return nil, errors.New("instagram: story page does not name the user")
		}
		reel = id
	}

	var answer struct {
		Reels map[string]parser.Reel `json:"reels"`
	}
	data, err := instagramGet(ctx, instagramSiteURL+"/api/v1/feed/reels_media/?reel_ids="+url.QueryEscape(reel), sessionID, o)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &answer); err != nil {
		return nil, fmt.Errorf("%w: answer is not json", ErrInstagramSession)
	}
	found, ok := answer.Reels[reel]
	if !ok {
		return nil, errStoryNotFound
	}
	if found.User.Private {
		return nil, errStoryPrivate
	}
	result, err := found.Result(item)
	if err == nil && len(result.Media) == 0 {
		return nil, errStoryNotFound
	}
	return result, err
}

// storyTarget returns the reel id of a highlight, or the username of a story
// and, for a link to one story, the id of that item.
func storyTarget(path string) (reel, username, item string) {
	if m := highlightPathRe.FindStringSubmatch(path); m != nil {
		id, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(m[1], "="))
		if err == nil && highlightIDRe.Match(id) {
			return string(id), "", ""
		}
		return "", "", ""
	}
	m := storyPathRe.FindStringSubmatch(path)
	switch {
	case m == nil || m[1] == "highlights" && m[2] == "":
		return "", "", ""
	case m[1] == "highlights":
		return "highlight:" + m[2], "", ""
	}
	return "", m[1], m[2]
}

// instagramGet never follows redirects, so the session cookie stays with
// Instagram's own host.
func instagramGet(ctx context.Context, target, sessionID string, o Options) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", o.UserAgent)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Referer", "https://www.instagram.com/")
	req.Header.Set("X-IG-App-ID", instagramWebAppID)
	req.AddCookie(&http.Cookie{Name: "sessionid", Value: sessionID})

	client, err := directClient(o)
	if err != nil {
		return nil, err
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("instagram: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDirectPage))
	if err != nil {
		return nil, fmt.Errorf("instagram: %w", err)
	}

	location := resp.Header.Get("Location")
	switch {
	case resp.StatusCode == http.StatusOK:
		return body, nil
	case resp.StatusCode == http.StatusNotFound:
		return nil, errStoryNotFound
	case resp.StatusCode >= 500:
		return nil, fmt.Errorf("instagram: unexpected status %d", resp.StatusCode)
	case location != "" && !strings.Contains(location, "/accounts/") && !strings.Contains(location, "/challenge/"):
		return nil, errStoryNotFound
	}
	var refusal struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &refusal)
	return nil, fmt.Errorf("%w: status %d %s", ErrInstagramSession, resp.StatusCode, refusal.Message)
}
