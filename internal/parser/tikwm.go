package parser

import (
	"encoding/json"
	"errors"
	"fmt"
)

type tikwmResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		Title  string   `json:"title"`
		Cover  string   `json:"cover"`
		Play   string   `json:"play"`
		Images []string `json:"images"`
	} `json:"data"`
}

func ParseTikWM(body string) (*Result, error) {
	var r tikwmResponse
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		return nil, fmt.Errorf("parser: tikwm: %w", err)
	}
	if r.Code != 0 {
		return nil, &ServiceError{Message: r.Msg}
	}
	result := &Result{Description: r.Data.Title, Preview: r.Data.Cover}
	for _, u := range r.Data.Images {
		if u != "" {
			result.Media = append(result.Media, Media{URL: u, Type: "image"})
		}
	}
	if len(result.Media) == 0 && r.Data.Play != "" {
		result.Media = []Media{{URL: r.Data.Play, Type: "video"}}
	}
	if len(result.Media) == 0 {
		return nil, errors.New("parser: tikwm: no media")
	}
	return result, nil
}
