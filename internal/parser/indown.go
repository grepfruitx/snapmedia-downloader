package parser

import (
	"errors"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

const maxNoticeRunes = 200

// ParseInDownForm returns the hidden fields of the download form on indown.io.
func ParseInDownForm(html string) (map[string]string, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, err
	}
	fields := map[string]string{}
	doc.Find("form#downloadForm input[type=hidden][name]").Each(func(_ int, in *goquery.Selection) {
		name, _ := in.Attr("name")
		fields[name], _ = in.Attr("value")
	})
	if fields["_token"] == "" {
		return nil, errors.New("parser: indown: no download form")
	}
	return fields, nil
}

// ParseInDown parses an indown.io result page. Every item has one button
// group whose first link is the direct file and whose second is a mirror.
func ParseInDown(html string) (*Result, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, err
	}
	result := &Result{}
	doc.Find("#result .btn-group-vertical").Each(func(_ int, buttons *goquery.Selection) {
		href, _ := buttons.Find("a[href]").First().Attr("href")
		if !strings.HasPrefix(href, "https://") {
			return
		}
		m := Media{URL: href, Type: "image"}
		if video := buttons.Closest("div[class*='col-']").Find("video"); video.Length() > 0 {
			m.Type = "video"
			m.Thumbnail, _ = video.Attr("poster")
		}
		result.Media = append(result.Media, m)
	})
	if len(result.Media) > 0 {
		return result, nil
	}

	doc.Find("script, style").Remove()
	if text := doc.Text(); strings.Contains(text, "Too many requests") {
		return nil, &ServiceError{Message: "Too many requests"}
	}
	notice := ""
	doc.Find("[class*=alert], [class*=toast], [class*=error]").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		notice = strings.Join(strings.Fields(s.Text()), " ")
		return notice == ""
	})
	if notice == "" {
		return nil, errors.New("parser: indown: no media")
	}
	if r := []rune(notice); len(r) > maxNoticeRunes {
		notice = string(r[:maxNoticeRunes])
	}
	return nil, &ServiceError{Message: notice}
}
