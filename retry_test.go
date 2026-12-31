package snapsave

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const (
	privateBody = `{"status":"ok","mess":"Error: Video is private. Please use the tool <b>Instagram Private Downloader</b>."}`
	errorBody   = `{"status":"ok","mess":"An error has occurred. Please try again!"}`
	okBody      = `{"status":"ok","data":"<div class=\"download-items\"><div class=\"download-items__btn\"><a href=\"https://example.com/v.mp4\" title=\"Download Video\">x</a></div></div>"}`
)

func fakeFastDL(t *testing.T, bodies ...string) *int {
	t.Helper()
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := bodies[min(hits, len(bodies)-1)]
		hits++
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	orig := instagramSearchURL
	instagramSearchURL = srv.URL
	t.Cleanup(func() { instagramSearchURL = orig })
	return &hits
}

func TestServiceErrorsAreRetried(t *testing.T) {
	cases := []struct {
		name    string
		bodies  []string
		success bool
		private bool
		hits    int
	}{
		{"recovers from a temporary error", []string{errorBody, okBody}, true, false, 2},
		{"recovers from a false private", []string{privateBody, privateBody, okBody}, true, false, 3},
		{"stays private", []string{privateBody}, false, true, 3},
		{"stays broken", []string{errorBody}, false, false, 3},
		{"no retry on success", []string{okBody}, true, false, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hits := fakeFastDL(t, tc.bodies...)
			resp := Download("https://www.instagram.com/reel/DhPQHcNhPbK/", &Options{Retry: 3, RetryDelay: time.Millisecond})
			if resp.Success != tc.success || resp.Private != tc.private || *hits != tc.hits {
				t.Fatalf("got %+v, hits %d", resp, *hits)
			}
		})
	}
}
