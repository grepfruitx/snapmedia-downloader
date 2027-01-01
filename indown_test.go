package snapsave

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const indownForm = `<form id="downloadForm"><input type="hidden" name="_token" value="t&amp;1"><input type="hidden" name="locale" value="en"><input name="link" value=""></form>`

const indownResult = `<div id="result">
<div class="col-md-4"><div class="image-link"><img src="p"></div><div class="btn-group-vertical"><a href="https://cdn/a.jpg?x=1&amp;y=2">1</a><a href="https://mirror/a">2</a></div></div>
<div class="col-md-4"><video poster="cover"><source src="v"></video><div class="btn-group-vertical"><a href="https://cdn/b.mp4">1</a><a href="https://mirror/b">2</a></div></div></div>`

func TestDownloadInstagramInDown(t *testing.T) {
	var page, answer string
	posts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gone" {
			http.Error(w, "gone", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodGet {
			page = r.URL.Path
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "s"})
			_, _ = w.Write([]byte(indownForm))
			return
		}
		posts++
		if c, err := r.Cookie("session"); err != nil || c.Value != "s" || r.FormValue("_token") != "t&1" || r.FormValue("locale") != "en" || r.FormValue("link") == "" {
			t.Errorf("unexpected request: cookie %v, form %v", c, r.PostForm)
		}
		_, _ = w.Write([]byte(indownForm + answer))
	}))
	defer srv.Close()
	orig := indownBaseURL
	indownBaseURL = srv.URL
	origSnap := snapsaveActionURL
	snapsaveActionURL = srv.URL + "/gone"
	defer func() {
		indownBaseURL, snapsaveActionURL = orig, origSnap
		indownPause.until = time.Time{}
	}()

	const reel, story = "https://www.instagram.com/reel/abc/", "https://www.instagram.com/stories/some.user/"
	for name, tc := range map[string]struct {
		link, answer, page string
		want               Response
		posts              int
	}{
		"result":    {reel, indownResult, "/", Response{Success: true}, 1},
		"story":     {story, indownResult, "/insta-stories-download", Response{Success: true}, 1},
		"limit":     {story, `<h4>Too many requests</h4><p>maximum 20 times</p>`, "/insta-stories-download", Response{Message: "Too many requests", Limited: true}, 1},
		"not found": {story, `<div class="alert alert-danger"> Story not found </div>`, "/insta-stories-download", Response{Message: "Story not found", NotFound: true}, 1},
		"private":   {reel, `<div class="alert">This account is private</div>`, "/", Response{Message: "This account is private", Private: true}, 2},
		"no result": {reel, ``, "/", Response{Message: "parser: indown: no media"}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			posts, answer = 0, tc.answer
			indownPause.until = time.Time{}
			got := Download(tc.link, &Options{Retry: 2, RetryDelay: 1})
			data := got.Data
			got.Data = nil
			got.Message, _, _ = strings.Cut(got.Message, " (snapsave")
			if *got != tc.want || page != tc.page || posts != tc.posts {
				t.Fatalf("got %+v, page %s, posts %d", got, page, posts)
			}
			if !tc.want.Success {
				return
			}
			if len(data.Media) != 2 || data.Media[0] != (Media{Type: MediaImage, URL: "https://cdn/a.jpg?x=1&y=2"}) || data.Media[1] != (Media{Type: MediaVideo, URL: "https://cdn/b.mp4", Thumbnail: "cover"}) {
				t.Fatalf("media %+v", data.Media)
			}
		})
	}
}
