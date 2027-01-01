package snapsave

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestDownloadInstagramStories(t *testing.T) {
	const (
		photo = `{"id":"11_5","media_type":1,"image_versions2":{"candidates":[{"url":"photo"}]}}`
		video = `{"id":"12_5","media_type":2,"video_versions":[{"url":"clip"}],"image_versions2":{"candidates":[{"url":"cover"}]}}`
		page  = `<script type="application/json">{"viewer":{"username":"me","id":"1"},"user":`
		reel  = "/api/v1/feed/reels_media/?reel_ids="
	)
	answers := map[string]string{
		"/stories/open/":          page + `{"username":"open","pk":"5","is_private":false}}</script>`,
		"/stories/closed/":        page + `{"username":"closed","pk":"6","is_private":true}}</script>`,
		"/stories/quiet/":         page + `{"username":"quiet","pk":"7","is_private":null}}</script>`,
		"/stories/changed/":       page + `null}</script>`,
		reel + "5":                `{"reels":{"5":{"items":[` + photo + `,` + video + `]}}}`,
		reel + "7":                `{"reels":{}}`,
		reel + "highlight%3A1836": `{"reels":{"highlight:1836":{"items":[` + video + `]}}}`,
		reel + "highlight%3A9":    `{"reels":{"highlight:9":{"user":{"is_private":true},"items":[` + video + `]}}}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("sessionid")
		if strings.HasPrefix(r.URL.Path, "/stories/") {
			if err == nil {
				t.Error("session sent for a public page")
			}
		} else if err != nil || c.Value != "good%3A1" {
			http.Redirect(w, r, "/accounts/login/", http.StatusFound)
			return
		}
		body, ok := answers[r.URL.RequestURI()]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	origURL, origTransport := instagramSiteURL, directTransport
	defer func() { instagramSiteURL, directTransport = origURL, origTransport }()
	instagramSiteURL = srv.URL

	image := Media{Type: MediaImage, URL: "photo"}
	clip := Media{Type: MediaVideo, URL: "clip", Thumbnail: "cover"}
	const site = "https://www.instagram.com"
	for name, tc := range map[string]struct {
		link, session     string
		want              []Media
		private, notFound bool
		sessionErr        bool
	}{
		"all stories":       {link: site + "/stories/open/", want: []Media{image, clip}},
		"one story":         {link: site + "/stories/open/12/?igsh=1", want: []Media{clip}},
		"expired story":     {link: site + "/stories/open/99", notFound: true},
		"no stories":        {link: site + "/stories/quiet/", notFound: true},
		"no such user":      {link: site + "/stories/nobody/", notFound: true},
		"page has changed":  {link: site + "/stories/changed/"},
		"private user":      {link: site + "/stories/closed/", private: true},
		"highlight":         {link: site + "/stories/highlights/1836/", want: []Media{clip}},
		"highlight share":   {link: site + "/s/aGlnaGxpZ2h0OjE4MzY?story_media_id=12_5", want: []Media{clip}},
		"private highlight": {link: site + "/stories/highlights/9/", private: true},
		"bad share":         {link: site + "/s/b3RoZXI6MQ"},
		"post":              {link: site + "/p/abc/"},
		"foreign host":      {link: "https://evil.example/stories/open/"},
		"dead session":      {link: site + "/stories/open/", session: "old", sessionErr: true},
	} {
		if tc.session == "" {
			tc.session = "good%3A1"
		}
		resp, err := DownloadInstagramStories(t.Context(), tc.link, tc.session, nil)
		if errors.Is(err, ErrInstagramSession) != tc.sessionErr || resp.Success != (tc.want != nil) || resp.Private != tc.private || resp.NotFound != tc.notFound {
			t.Errorf("%s: got %+v, err %v", name, resp, err)
		}
		if resp.Success && !reflect.DeepEqual(resp.Data.Media, tc.want) {
			t.Errorf("%s: media %+v", name, resp.Data.Media)
		}
	}

	instagramSiteURL = site
	directTransport = pages{
		"www.instagram.com/stories/hidden/":        "-> /accounts/login/?next=x",
		"www.instagram.com/accounts/login/?next=x": "",
	}
	if _, err := DownloadInstagramStories(t.Context(), site+"/stories/hidden/", "s", nil); !errors.Is(err, ErrInstagramSession) {
		t.Errorf("hidden profile was not asked with the session: %v", err)
	}

	directTransport = pages{"www.instagram.com/share/abc": "-> /stories/quiet/1/", "www.instagram.com/stories/quiet/1/": ""}
	_, final, err := directPage(t.Context(), site+"/share/abc", Options{}, "instagram.com")
	if err != nil {
		t.Fatal(err)
	}
	if _, username, item := storyTarget(final.Path); username != "quiet" || item != "1" {
		t.Errorf("share link resolved to %s", final)
	}
}
