package parser

import (
	"encoding/json"
	"errors"
	"strings"
)

var ErrTikTokSlideshow = errors.New("parser: tiktok post is a photo slideshow")

type tiktokAPIResponse struct {
	Success   bool   `json:"success"`
	Message   string `json:"message"`
	Title     string `json:"title"`
	Cover     string `json:"cover"`
	VideoNoWM string `json:"video_nowm"`
	Audio     string `json:"audio"`
}

func ParseTikTokAPI(body string) (*Result, error) {
	var r tiktokAPIResponse
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		return nil, err
	}
	if !r.Success {
		if r.Message != "" {
			return nil, &ServiceError{Message: r.Message}
		}
		return nil, errors.New("parser: tiktok request failed")
	}
	if r.VideoNoWM == "" {
		return nil, errors.New("parser: tiktok: no video url")
	}
	if r.VideoNoWM == r.Audio || strings.Contains(r.VideoNoWM, "mime_type=audio") {
		return nil, ErrTikTokSlideshow
	}
	return &Result{
		Description: r.Title,
		Preview:     r.Cover,
		Media:       []Media{{URL: r.VideoNoWM, Type: "video"}},
	}, nil
}
