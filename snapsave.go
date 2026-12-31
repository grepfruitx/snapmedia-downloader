package snapsave

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"time"

	"github.com/grepfruitx/snapmedia-downloader/internal/httpclient"
	"github.com/grepfruitx/snapmedia-downloader/internal/parser"
	"github.com/grepfruitx/snapmedia-downloader/internal/urlmatch"
)

const defaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/138.0.0.0 Safari/537.36"

var (
	instagramSearchURL = "https://saveinsta.to/api/ajaxSearch"
	savefSearchURL     = "https://savef.app/api/ajaxSearch"
	tiktokAPIURL       = "https://tiktokdownloaderr.id/api/downloader.php"
	tikwmAPIURL        = "https://www.tikwm.com/api/"
	twitterHomeURL     = "https://twitterdownloader.snapsave.app/"
	twitterActionURL   = "https://twitterdownloader.snapsave.app/action.php"
)

func resolveOptions(opts *Options) Options {
	resolved := Options{
		Retry:      1,
		RetryDelay: 500 * time.Millisecond,
		UserAgent:  defaultUserAgent,
		Timeout:    15 * time.Second,
	}
	if opts == nil {
		return resolved
	}
	if opts.Retry > 0 {
		resolved.Retry = opts.Retry
	}
	if opts.RetryDelay > 0 {
		resolved.RetryDelay = opts.RetryDelay
	}
	if opts.UserAgent != "" {
		resolved.UserAgent = opts.UserAgent
	}
	resolved.Proxy = opts.Proxy
	resolved.Timeout = opts.Timeout
	return resolved
}

func toClientOpts(o Options) httpclient.Options {
	return httpclient.Options{Retry: o.Retry, RetryDelay: o.RetryDelay, UserAgent: o.UserAgent, Proxy: o.Proxy, Timeout: o.Timeout}
}

func toData(r *parser.Result) *Data {
	media := make([]Media, len(r.Media))
	for i, m := range r.Media {
		media[i] = Media{
			Resolution:   m.Resolution,
			ShouldRender: m.ShouldRender,
			Thumbnail:    m.Thumbnail,
			Type:         MediaType(m.Type),
			URL:          m.URL,
		}
	}
	return &Data{Description: r.Description, Preview: r.Preview, Media: media}
}

// Download fetches and extracts media for a Facebook, Instagram, TikTok or
// Twitter (X) URL. It never returns a Go error; failures are reported via
// Response.Success/Message, mirroring the original API's response contract.
func Download(rawURL string, opts *Options) *Response {
	return DownloadWithContext(context.Background(), rawURL, opts)
}

// DownloadWithContext fetches media while respecting the provided context.
// If the context is canceled or a timeout is reached, the request is aborted.
func DownloadWithContext(ctx context.Context, rawURL string, opts *Options) *Response {
	if ctx == nil {
		ctx = context.Background()
	}

	o := resolveOptions(opts)

	if !urlmatch.IsValid(rawURL) {
		return &Response{Success: false, Message: "Invalid URL"}
	}

	form := url.Values{"url": {urlmatch.Normalize(rawURL)}}

	data, err := retryServiceErrors(ctx, o, func() (*Data, error) {
		switch {
		case urlmatch.TikTok.MatchString(rawURL):
			return downloadTikTokWithContext(ctx, form, o)
		case urlmatch.Twitter.MatchString(rawURL):
			return downloadTwitterWithContext(ctx, form, o)
		case urlmatch.Instagram.MatchString(rawURL):
			return downloadAjaxSearchWithContext(ctx, instagramSearchURL, form.Get("url"), parser.ParseFastDL, o)
		default:
			return downloadAjaxSearchWithContext(ctx, savefSearchURL, form.Get("url"), parser.ParseSaveF, o)
		}
	})
	if err != nil {
		var serviceErr *parser.ServiceError
		private := errors.As(err, &serviceErr) && serviceErr.Private()
		return &Response{Success: false, Message: err.Error(), Private: private}
	}
	return &Response{Success: true, Data: data}
}

func retryServiceErrors(ctx context.Context, o Options, fetch func() (*Data, error)) (*Data, error) {
	for attempt := 1; ; attempt++ {
		data, err := fetch()
		var serviceErr *parser.ServiceError
		if err == nil || attempt >= o.Retry || !errors.As(err, &serviceErr) {
			return data, err
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(o.RetryDelay):
		}
	}
}

// downloadAjaxSearchWithContext queries an /api/ajaxSearch endpoint
// (saveinsta.to for Instagram, savef.app for Facebook) and parses the HTML it
// returns with parse.
func downloadAjaxSearchWithContext(ctx context.Context, searchURL, mediaURL string, parse func(string) (*parser.Result, error), o Options) (*Data, error) {
	u, err := url.Parse(searchURL)
	if err != nil {
		return nil, err
	}
	origin := u.Scheme + "://" + u.Host
	form := url.Values{"q": {mediaURL}, "t": {"media"}, "lang": {"en"}, "v": {"v2"}}
	body, err := httpclient.DoWithContext(httpclient.Request{
		Method: "POST",
		URL:    searchURL,
		Headers: map[string]string{
			"accept":           "*/*",
			"content-type":     "application/x-www-form-urlencoded; charset=UTF-8",
			"origin":           origin,
			"referer":          origin + "/en",
			"x-requested-with": "XMLHttpRequest",
		},
		Body: form.Encode(),
	}, toClientOpts(o), ctx)
	if err != nil {
		return nil, err
	}
	html, err := parser.ParseAjaxSearch(body)
	if err != nil {
		return nil, err
	}
	result, err := parse(html)
	if err != nil {
		return nil, err
	}
	return toData(result), nil
}

func downloadTikTok(form url.Values, o Options) (*Data, error) {
	return downloadTikTokWithContext(context.Background(), form, o)
}

func downloadTikTokWithContext(ctx context.Context, form url.Values, o Options) (*Data, error) {
	data, err := fetchTikTok(ctx, tiktokAPIURL, form, parser.ParseTikTokAPI, o)
	if err == nil {
		return data, nil
	}
	if data, fallbackErr := fetchTikTok(ctx, tikwmAPIURL, form, parser.ParseTikWM, o); fallbackErr == nil {
		return data, nil
	}
	return nil, err
}

func fetchTikTok(ctx context.Context, apiURL string, form url.Values, parse func(string) (*parser.Result, error), o Options) (*Data, error) {
	body, err := httpclient.DoWithContext(httpclient.Request{
		Method:  "POST",
		URL:     apiURL,
		Headers: map[string]string{"content-type": "application/x-www-form-urlencoded"},
		Body:    form.Encode(),
	}, toClientOpts(o), ctx)
	if err != nil {
		return nil, err
	}

	result, err := parse(body)
	if err != nil {
		return nil, err
	}
	return toData(result), nil
}

type twitterActionResponse struct {
	Data string `json:"data"`
}

func downloadTwitter(form url.Values, o Options) (*Data, error) {
	return downloadTwitterWithContext(context.Background(), form, o)
}

func downloadTwitterWithContext(ctx context.Context, form url.Values, o Options) (*Data, error) {
	home, err := httpclient.DoWithContext(httpclient.Request{
		Method: "GET",
		URL:    twitterHomeURL,
	}, toClientOpts(o), ctx)
	if err != nil {
		return nil, err
	}
	token, err := parser.ExtractInputValue(home, "token")
	if err != nil {
		return nil, err
	}
	form.Set("token", token)

	body, err := httpclient.DoWithContext(httpclient.Request{
		Method: "POST",
		URL:    twitterActionURL,
		Headers: map[string]string{
			"accept":       "*/*",
			"content-type": "application/x-www-form-urlencoded",
			"origin":       "https://twitterdownloader.snapsave.app",
			"referer":      "https://twitterdownloader.snapsave.app/",
		},
		Body: form.Encode(),
	}, toClientOpts(o), ctx)
	if err != nil {
		return nil, err
	}

	var action twitterActionResponse
	if err := json.Unmarshal([]byte(body), &action); err != nil {
		return nil, err
	}
	result, err := parser.ParseTwitter(action.Data)
	if err != nil {
		return nil, err
	}
	return toData(result), nil
}
