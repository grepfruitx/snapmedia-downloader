package snapsave

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/grepfruitx/snapmedia-downloader/internal/decrypt"
	"github.com/grepfruitx/snapmedia-downloader/internal/httpclient"
	"github.com/grepfruitx/snapmedia-downloader/internal/parser"
)

const (
	maxSnapSaveTimeout = 40 * time.Second
	indownPauseTime    = 10 * time.Minute
)

var snapsaveActionURL = "https://snapsave.app/action.php"

// indownPause keeps requests away from indown.io after it reports its quota.
var indownPause struct {
	mu    sync.Mutex
	until time.Time
}

// downloadInstagram asks indown.io first, because it answers in seconds.
// snapsave.app takes up to half a minute but has no such hourly quota.
func downloadInstagram(ctx context.Context, mediaURL string, o Options) (*Data, error) {
	data, err := downloadInDownUnlessPaused(ctx, mediaURL, o)
	var serviceErr *parser.ServiceError
	if err == nil || errors.As(err, &serviceErr) && (serviceErr.NotFound() || serviceErr.Private()) {
		return data, err
	}
	data, snapErr := downloadSnapSave(ctx, mediaURL, o)
	if snapErr != nil {
		return nil, fmt.Errorf("%w (snapsave: %s)", err, snapErr.Error())
	}
	return data, nil
}

func downloadInDownUnlessPaused(ctx context.Context, mediaURL string, o Options) (*Data, error) {
	indownPause.mu.Lock()
	paused := time.Now().Before(indownPause.until)
	indownPause.mu.Unlock()
	if paused {
		return nil, &parser.ServiceError{Message: "Too many requests"}
	}
	data, err := downloadInDown(ctx, mediaURL, o)
	var serviceErr *parser.ServiceError
	if errors.As(err, &serviceErr) && serviceErr.Limited() {
		indownPause.mu.Lock()
		indownPause.until = time.Now().Add(indownPauseTime)
		indownPause.mu.Unlock()
	}
	return data, err
}

func downloadSnapSave(ctx context.Context, mediaURL string, o Options) (*Data, error) {
	if o.Timeout <= 0 || o.Timeout > maxSnapSaveTimeout {
		o.Timeout = maxSnapSaveTimeout
	}
	o.Retry = 1
	body, err := httpclient.DoWithContext(httpclient.Request{
		Method: "POST",
		URL:    snapsaveActionURL,
		Headers: map[string]string{
			"accept":       "*/*",
			"content-type": "application/x-www-form-urlencoded",
			"origin":       "https://snapsave.app",
			"referer":      "https://snapsave.app/",
		},
		Body: url.Values{"url": {mediaURL}}.Encode(),
	}, toClientOpts(o), ctx)
	if err != nil {
		return nil, err
	}
	html, err := decrypt.DecryptSnapSave(body)
	if err != nil {
		return nil, err
	}
	result, err := parser.ParseSnapSave(html)
	if err != nil {
		return nil, err
	}
	for _, m := range result.Media {
		if m.URL == "" {
			return nil, errors.New("media without a link")
		}
	}
	return toData(result), nil
}
