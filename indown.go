package snapsave

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"

	"github.com/grepfruitx/snapmedia-downloader/internal/parser"
)

const maxInDownPage = 8 << 20

var indownBaseURL = "https://indown.io"

// downloadInstagram submits the indown.io form: the page hands out a session
// cookie and a CSRF token that the form post must carry. The site allows 20
// downloads per hour and answers with a "Too many requests" notice after that.
func downloadInstagram(ctx context.Context, mediaURL string, o Options) (*Data, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Jar: jar, Timeout: o.Timeout}
	if o.Proxy != "" {
		proxy, err := url.Parse(o.Proxy)
		if err != nil {
			return nil, err
		}
		client.Transport = &http.Transport{Proxy: http.ProxyURL(proxy)}
	}

	page := indownBaseURL + "/"
	if strings.Contains(mediaURL, "/stories/") || strings.Contains(mediaURL, "instagram.com/s/") {
		page = indownBaseURL + "/insta-stories-download"
	}
	html, referer, err := indownRequest(ctx, client, o, page, "", nil)
	if err != nil {
		return nil, err
	}
	fields, err := parser.ParseInDownForm(html)
	if err != nil {
		return nil, err
	}
	form := url.Values{"link": {mediaURL}}
	for name, value := range fields {
		form.Set(name, value)
	}
	html, _, err = indownRequest(ctx, client, o, indownBaseURL+"/download", referer, form)
	if err != nil {
		return nil, err
	}
	result, err := parser.ParseInDown(html)
	if err != nil {
		return nil, err
	}
	return toData(result), nil
}

func indownRequest(ctx context.Context, client *http.Client, o Options, target, referer string, form url.Values) (html, finalURL string, err error) {
	method, body := http.MethodGet, io.Reader(nil)
	if form != nil {
		method, body = http.MethodPost, strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", o.UserAgent)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", indownBaseURL)
		req.Header.Set("Referer", referer)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("indown: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxInDownPage))
	if err != nil {
		return "", "", fmt.Errorf("indown: %w", err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return "", "", &parser.ServiceError{Message: "Too many requests"}
	}
	if resp.StatusCode >= 400 {
		return "", "", fmt.Errorf("indown: unexpected status %d from %s", resp.StatusCode, target)
	}
	return string(data), resp.Request.URL.String(), nil
}
