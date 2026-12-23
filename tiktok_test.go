package snapsave

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTikTokFallback(t *testing.T) {
	const (
		video     = `{"success":true,"video_nowm":"https://e.com/v.mp4","audio":"https://e.com/a.mp3"}`
		slideshow = `{"success":true,"video_nowm":"https://e.com/a?mime_type=audio_mpeg","audio":"https://e.com/a?mime_type=audio_mpeg"}`
		failed    = `{"success":false,"message":"primary failed"}`
		images    = `{"code":0,"data":{"play":"https://e.com/a.mp3","images":["https://e.com/1.jpg","https://e.com/2.jpg"]}}`
		play      = `{"code":0,"data":{"play":"https://e.com/v2.mp4"}}`
		refused   = `{"code":-1,"msg":"Url parsing is failed!"}`
	)
	cases := []struct {
		name, primary, fallback string
		urls                    []string
		kind                    MediaType
		message                 string
	}{
		{"video needs no fallback", video, refused, []string{"https://e.com/v.mp4"}, MediaVideo, ""},
		{"slideshow becomes photos", slideshow, images, []string{"https://e.com/1.jpg", "https://e.com/2.jpg"}, MediaImage, ""},
		{"slideshow never becomes audio", slideshow, refused, nil, "", "parser: tiktok post is a photo slideshow"},
		{"failed primary uses the fallback video", failed, play, []string{"https://e.com/v2.mp4"}, MediaVideo, ""},
		{"both failed keeps the primary error", failed, refused, nil, "", "primary failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			serve := func(body string) string {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
				t.Cleanup(srv.Close)
				return srv.URL
			}
			orig, origFallback := tiktokAPIURL, tikwmAPIURL
			tiktokAPIURL, tikwmAPIURL = serve(tc.primary), serve(tc.fallback)
			t.Cleanup(func() { tiktokAPIURL, tikwmAPIURL = orig, origFallback })

			resp := Download("https://vt.tiktok.com/ZSGvB9sHD/", &Options{Retry: 1})
			if resp.Message != tc.message || resp.Success != (tc.message == "") {
				t.Fatalf("got %+v", resp)
			}
			if resp.Data == nil {
				return
			}
			if len(resp.Data.Media) != len(tc.urls) {
				t.Fatalf("media = %+v", resp.Data.Media)
			}
			for i, m := range resp.Data.Media {
				if m.URL != tc.urls[i] || m.Type != tc.kind {
					t.Errorf("media[%d] = %+v", i, m)
				}
			}
		})
	}
}
