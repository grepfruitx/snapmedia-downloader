package snapsave

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// packSnapSave wraps a script the way snapsave.app answers, in base 9 with "j"
// between characters.
func packSnapSave(script string) string {
	var packed strings.Builder
	for _, c := range []byte(script) {
		digits := ""
		for v := int(c) + 3; v > 0; v /= 9 {
			digits = string("abcdefghi"[v%9]) + digits
		}
		packed.WriteString(digits + "j")
	}
	return fmt.Sprintf(`eval(function(){return decodeURIComponent(escape(r))}("%s",7,"abcdefghij",3,9,1))`, packed.String())
}

func TestInstagramFallsBackToSnapSave(t *testing.T) {
	const page = `<div class="download-items"><div class="download-items__thumb"><img src="cover"></div><div class="download-items__btn"><a href="https://cdn/clip"><span>Download Video</span></a></div></div>`
	indown, snap, notice := 0, 0, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/action.php":
			snap++
			if r.FormValue("url") == "" {
				t.Error("no url in the form")
			}
			_, _ = w.Write([]byte(packSnapSave(`getElementById("download-section").innerHTML = "` + page + `"; document.getElementById("inputData").remove(); `)))
		case r.Method == http.MethodGet:
			_, _ = w.Write([]byte(indownForm))
		default:
			indown++
			_, _ = w.Write([]byte(indownForm + `<div class="alert">` + notice + `</div>`))
		}
	}))
	defer srv.Close()
	origInDown, origSnap := indownBaseURL, snapsaveActionURL
	defer func() {
		indownBaseURL, snapsaveActionURL = origInDown, origSnap
		indownPause.until = time.Time{}
	}()
	indownBaseURL, snapsaveActionURL = srv.URL, srv.URL+"/action.php"
	indownPause.until = time.Time{}

	const story = "https://www.instagram.com/stories/user/"
	notice = "Story not found"
	if got := Download(story, nil); !got.NotFound || snap != 0 {
		t.Errorf("missing story: %+v, snapsave asked %d times", got, snap)
	}
	notice, indown = "Too many requests", 0
	for range 2 {
		got := Download(story, nil)
		if !got.Success || len(got.Data.Media) != 1 || got.Data.Media[0].URL != "https://cdn/clip" {
			t.Errorf("over the quota: %+v", got)
		}
	}
	if indown != 1 || snap != 2 {
		t.Errorf("indown asked %d times, snapsave %d", indown, snap)
	}
}
