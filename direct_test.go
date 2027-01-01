package snapsave

import (
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

type pages map[string]string

func (p pages) RoundTrip(r *http.Request) (*http.Response, error) {
	resp := &http.Response{StatusCode: http.StatusNotFound, Header: http.Header{}, Request: r, Body: io.NopCloser(strings.NewReader(""))}
	body, ok := p[r.URL.Host+r.URL.RequestURI()]
	if target, isRedirect := strings.CutPrefix(body, "-> "); isRedirect {
		resp.StatusCode = http.StatusFound
		resp.Header.Set("Location", target)
	} else if ok {
		resp.StatusCode = http.StatusOK
		resp.Body = io.NopCloser(strings.NewReader(`<script type="application/json"  data-sjs>{"require":[[` + body + `]]}</script>`))
	}
	return resp, nil
}

func TestDownloadDirect(t *testing.T) {
	const (
		photo = `"media_type":1,"image_versions2":{"candidates":[{"url":"large"},{"url":"small"}]}`
		video = `"media_type":2,"video_versions":[{"url":"clip"},{"url":"clip2"}],"image_versions2":{"candidates":[{"url":"cover"}]}`
		noVid = `"media_type":2,"video_versions":null,"image_versions2":{"candidates":[{"url":"cover"}]}`
		files = `"videoDeliveryLegacyFields":{"browser_native_hd_url":`
	)
	orig := directTransport
	defer func() { directTransport = orig }()
	directTransport = pages{
		"www.instagram.com/p/photo/":          `{"code":"photo"},{"code":"other",` + video + `},{"code":"photo",` + photo + `}`,
		"www.instagram.com/p/reel/":           `{"code":"reel",` + video + `}`,
		"www.instagram.com/p/car/":            `{"code":"car",` + photo + `,"carousel_media":[{` + photo + `},{` + video + `}]}`,
		"www.instagram.com/p/broken/":         `{"code":"broken",` + photo + `,"carousel_media":[{` + photo + `},{` + noVid + `}]}`,
		"www.instagram.com/p/closed/":         `{"code":"other",` + photo + `}`,
		"www.instagram.com/reel/reel/?igsh=1": "",
		"www.instagram.com/share/reel/xyz":    "-> /reel/reel/?igsh=1",
		"www.instagram.com/share/story":       "-> /stories/user/1/",
		"www.instagram.com/share/away":        "-> http://127.0.0.1/p/photo/",
		"www.threads.com/@u/post/vid":         `{"code":"vid",` + video + `,"caption":{"text":" hi "},"carousel_media":null}`,
		"www.threads.com/@u/post/txt":         `{"code":"txt","media_type":19,"caption":{"text":"words"},"image_versions2":{"candidates":[]}}`,
		"www.facebook.com/reel/1":             `{"id":"2",` + files + `"alien"}},{"id":"1",` + files + `"hd","browser_native_sd_url":"sd"}}`,
		"www.facebook.com/watch/?v=1":         `{"id":"1",` + files + `null,"browser_native_sd_url":"sd"}}`,
		"www.facebook.com/page/videos/name/1": `{"id":"2",` + files + `"alien"}}`,
		"fb.watch/abc/":                       "-> https://www.facebook.com/watch/?v=1",
		"www.facebook.com/share/p/abc/":       "-> https://www.facebook.com/page/posts/1",
		"www.facebook.com/page/posts/1":       `{"id":"1",` + files + `"hd"}}`,
	}
	image := Media{Type: MediaImage, URL: "large"}
	clip := Media{Type: MediaVideo, URL: "clip", Thumbnail: "cover"}

	for link, want := range map[string]*Data{
		"https://www.instagram.com/p/photo/?igsh=1":              {Media: []Media{image}},
		"https://instagram.com/user/reel/reel/":                  {Media: []Media{clip}},
		"https://www.instagram.com/p/car":                        {Media: []Media{image, clip}},
		"https://www.instagram.com/share/reel/xyz":               {Media: []Media{clip}},
		"https://www.instagram.com/p/broken/":                    nil,
		"https://www.instagram.com/p/closed/":                    nil,
		"https://www.instagram.com/p/missing/":                   nil,
		"https://www.instagram.com/share/story":                  nil,
		"https://www.instagram.com/share/away":                   nil,
		"https://www.instagram.com/stories/user/":                nil,
		"https://www.threads.net/@u/post/vid?x=1":                {Description: "hi", Media: []Media{clip}},
		"https://www.threads.com/@u/post/txt/media":              {Description: "words", Media: []Media{}},
		"https://www.threads.com/@u":                             nil,
		"https://www.facebook.com/reel/1":                        {Media: []Media{{Type: MediaVideo, URL: "hd"}}},
		"https://fb.watch/abc/":                                  {Media: []Media{{Type: MediaVideo, URL: "sd"}}},
		"https://www.facebook.com/page/videos/name/1":            nil,
		"https://www.facebook.com/share/p/abc/":                  nil,
		"https://facebook.com.evil.example/reel/1":               nil,
		"http://127.0.0.1/?u=https://www.instagram.com/p/photo/": nil,
		"https://x.com/user/status/1":                            nil,
	} {
		got := DownloadDirect(t.Context(), link, nil)
		if got.Success != (want != nil) || !reflect.DeepEqual(got.Data, want) {
			t.Errorf("%s: got %+v %+v", link, got, got.Data)
		}
	}
}
