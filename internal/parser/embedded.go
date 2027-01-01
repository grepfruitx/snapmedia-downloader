package parser

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

// The logic in this file follows ahmedrangel/media-scraper (MIT): Instagram,
// Threads and Facebook ship the post as JSON inside <script> tags.

var (
	jsonScriptRe = regexp.MustCompile(`(?s)<script[^>]*type="application/json"[^>]*>(.*?)</script>`)

	numericRe = regexp.MustCompile(`^\d+$`)

	errNoEmbeddedMedia = errors.New("page carries no media for this post")
)

const metaVideo = 2

type metaFile struct {
	URL string `json:"url"`
}

type metaItem struct {
	MediaType     int        `json:"media_type"`
	VideoVersions []metaFile `json:"video_versions"`
	Images        struct {
		Candidates []metaFile `json:"candidates"`
	} `json:"image_versions2"`
}

type metaPost struct {
	metaItem
	Carousel []metaItem `json:"carousel_media"`
	Caption  struct {
		Text string `json:"text"`
	} `json:"caption"`
}

func (i metaItem) media() (Media, error) {
	cover := ""
	if len(i.Images.Candidates) > 0 {
		cover = i.Images.Candidates[0].URL
	}
	switch {
	case len(i.VideoVersions) > 0 && i.VideoVersions[0].URL != "":
		return Media{Type: "video", URL: i.VideoVersions[0].URL, Thumbnail: cover}, nil
	case i.MediaType != metaVideo && cover != "":
		return Media{Type: "image", URL: cover}, nil
	}
	return Media{}, errNoEmbeddedMedia
}

// ParseInstagramPage reads the post with the given shortcode from its page.
func ParseInstagramPage(page, code string) (*Result, error) {
	result, err := parseMetaPost(page, code)
	if err != nil {
		return nil, err
	}
	if len(result.Media) == 0 {
		return nil, errNoEmbeddedMedia
	}
	return result, nil
}

// ParseThreadsPage reads the post with the given shortcode from its page. A
// text post has a Description and no Media.
func ParseThreadsPage(page, code string) (*Result, error) {
	return parseMetaPost(page, code)
}

func parseMetaPost(page, code string) (*Result, error) {
	raw := findEmbedded(page, `"`+code+`"`, func(o map[string]any) bool {
		_, hasMedia := o["image_versions2"]
		return hasMedia && o["code"] == code
	})
	if raw == nil {
		return nil, errNoEmbeddedMedia
	}
	var post metaPost
	if err := remarshal(raw, &post); err != nil {
		return nil, err
	}

	result := &Result{Description: strings.TrimSpace(post.Caption.Text)}
	items := post.Carousel
	if len(items) == 0 {
		if post.MediaType != metaVideo && len(post.VideoVersions) == 0 && len(post.Images.Candidates) == 0 {
			return result, nil
		}
		items = []metaItem{post.metaItem}
	}
	for _, item := range items {
		m, err := item.media()
		if err != nil {
			return nil, err
		}
		result.Media = append(result.Media, m)
	}
	return result, nil
}

// ParseFacebookPage reads the video with the given id from its page. The page
// also lists unrelated videos, so only an exact id counts.
func ParseFacebookPage(page, videoID string) (*Result, error) {
	const files = "videoDeliveryLegacyFields"
	raw := findEmbedded(page, files, func(o map[string]any) bool {
		f, ok := o[files].(map[string]any)
		return ok && o["id"] == videoID && (isLink(f["browser_native_hd_url"]) || isLink(f["browser_native_sd_url"]))
	})
	if raw == nil {
		return nil, errNoEmbeddedMedia
	}
	var video struct {
		Files struct {
			HD string `json:"browser_native_hd_url"`
			SD string `json:"browser_native_sd_url"`
		} `json:"videoDeliveryLegacyFields"`
	}
	if err := remarshal(raw, &video); err != nil {
		return nil, err
	}
	link := video.Files.HD
	if link == "" {
		link = video.Files.SD
	}
	return &Result{Media: []Media{{Type: "video", URL: link}}}, nil
}

func isLink(v any) bool {
	s, _ := v.(string)
	return s != ""
}

func findEmbedded(page, marker string, match func(map[string]any) bool) map[string]any {
	for _, script := range jsonScriptRe.FindAllStringSubmatch(page, -1) {
		if !strings.Contains(script[1], marker) {
			continue
		}
		var root any
		if json.Unmarshal([]byte(script[1]), &root) != nil {
			continue
		}
		if found := findObject(root, match); found != nil {
			return found
		}
	}
	return nil
}

func findObject(node any, match func(map[string]any) bool) map[string]any {
	switch n := node.(type) {
	case map[string]any:
		if match(n) {
			return n
		}
		for _, child := range n {
			if found := findObject(child, match); found != nil {
				return found
			}
		}
	case []any:
		for _, child := range n {
			if found := findObject(child, match); found != nil {
				return found
			}
		}
	}
	return nil
}

func remarshal(from map[string]any, to any) error {
	data, err := json.Marshal(from)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, to)
}

// Reel is one story tray or highlight from Instagram's reels_media answer.
type Reel struct {
	User struct {
		Private bool `json:"is_private"`
	} `json:"user"`
	Items []struct {
		metaItem
		ID string `json:"id"`
	} `json:"items"`
}

// Result returns all items, or only the one with the given id.
func (r Reel) Result(itemID string) (*Result, error) {
	result := &Result{}
	for _, item := range r.Items {
		if id, _, _ := strings.Cut(item.ID, "_"); itemID != "" && id != itemID {
			continue
		}
		m, err := item.media()
		if err != nil {
			return nil, err
		}
		result.Media = append(result.Media, m)
	}
	return result, nil
}

// ParseInstagramUser finds the numeric id of the user on their story page.
func ParseInstagramUser(page, username string) (id string, private bool) {
	user := findEmbedded(page, `"username"`, func(o map[string]any) bool {
		name, _ := o["username"].(string)
		return strings.EqualFold(name, username) && userID(o) != ""
	})
	if user == nil {
		return "", false
	}
	private, _ = user["is_private"].(bool)
	return userID(user), private
}

func userID(user map[string]any) string {
	for _, key := range []string{"pk", "id"} {
		if id, _ := user[key].(string); numericRe.MatchString(id) {
			return id
		}
	}
	return ""
}
