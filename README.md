# snapmedia-downloader

Download Instagram, Facebook, TikTok and Twitter (X) media via indown.io / savef.app / tiktokdownloaderr.id / twitterdownloader.snapsave.app. Go port of [snapsave-media-downloader](https://github.com/ahmedrangel/snapsave-media-downloader).

## Install

```bash
go get github.com/grepfruitx/snapmedia-downloader
```

## Library usage

```go
package main

import (
	"fmt"

	snapsave "github.com/grepfruitx/snapmedia-downloader"
)

func main() {
	resp := snapsave.Download("https://www.instagram.com/reel/C51YHfWJwHK/", nil)
	if !resp.Success {
		fmt.Println("error:", resp.Message)
		return
	}
	for _, m := range resp.Data.Media {
		fmt.Println(m.Type, m.URL)
	}
}
```

`Download` never returns a Go `error` — failures are reported via `Response.Success` / `Response.Message`, matching the original library's response contract.

### Options

```go
resp := snapsave.Download(url, &snapsave.Options{
	Retry:      3,                      // default 1
	RetryDelay: 500 * time.Millisecond, // default 500ms
	UserAgent:  "custom-ua",            // default Chrome UA
	Proxy:      "http://user:pass@proxy.example.com:8080", // http, https, or socks5
})
```

## CLI usage

```bash
go install github.com/grepfruitx/snapmedia-downloader/cmd/snapmedia@latest
```

```bash
# print the JSON response
snapmedia "https://www.instagram.com/reel/C51YHfWJwHK/"

# save the media to disk instead (file, or directory when there are multiple items)
snapmedia -o ./downloads "https://www.facebook.com/watch?v=1234567890123456"
```

Flags:

| Flag | Default | Description |
|---|---|---|
| `--retry` | `1` | number of retry attempts |
| `--retry-delay` | `500ms` | delay between retries |
| `--user-agent` | Chrome UA | custom `User-Agent` header |
| `--proxy` | _(none)_ | proxy URL: `http://`, `https://`, or `socks5://` |
| `-o` | _(none)_ | save media here instead of printing JSON (file for a single item, directory for multiple) |

## Project layout

```
snapmedia-downloader/
├── snapsave.go          # public API: Download(url, opts)
├── types.go             # Media, Data, Response, Options
├── cmd/snapmedia/       # CLI
└── internal/
    ├── urlmatch/        # platform URL regexes + normalization
    ├── decrypt/         # snapsave.app response decoding (legacy, unused)
    ├── parser/          # HTML/JSON extraction (goquery)
    └── httpclient/       # HTTP client with retry + proxy support
```

## Backends per platform

| Platform | Backend |
|---|---|
| Instagram (posts, reels, carousels, stories) | `indown.io` (20 downloads per hour), then `snapsave.app` (slow) |
| Facebook | `savef.app` |
| TikTok | `tiktokdownloaderr.id`, then `tikwm.com` (photo slideshows, fallback) |
| Twitter (X) | `twitterdownloader.snapsave.app` |

`DownloadDirect` uses none of these services. It reads Instagram posts and reels, Threads posts and Facebook videos from the JSON inside the platform's own page (the approach of [media-scraper](https://github.com/ahmedrangel/media-scraper), MIT). Posts that need a login still go through `Download`.

`DownloadInstagramStories` reads public stories and highlights, photos and videos, with the `sessionid` cookie of an Instagram account you provide. Instagram may restrict accounts used this way, so use a separate one. Private profiles are refused.

## Known limitations

These are third-party scraping services with no stability guarantees; endpoints may break or add anti-scraping measures whenever the target sites change. `snaptik.app` (the original TikTok backend) was dropped after it added a client-side bot-detection challenge (`POST /api/token` issues an encrypted puzzle that must be solved and echoed back as an `X-Verify` header) — this port does not attempt to work around active bot-detection, so TikTok now goes through `tiktokdownloaderr.id` instead, which has no such gate at the time of writing.

`snapsave.app` answers in 10-25 seconds and reports missing stories and its own failures with the same "Unable to connect" message. `fastdl.to` and `saveinsta.to` served Instagram until they put a Cloudflare challenge on their API. For Facebook only the best directly downloadable MP4 quality is returned; qualities that require server-side rendering are skipped. `savef.app` rate-limits bursts with HTTP 429.

## Development

```bash
go test ./...
golangci-lint run ./...
```
