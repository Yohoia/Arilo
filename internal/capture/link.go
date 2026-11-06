package capture

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

// LinkInfo is what a link card shows of the page.
type LinkInfo struct {
	Title       string
	Description string
	Image       []byte // PNG thumbnail of the page's image, or nil
}

var linkClient = &http.Client{Timeout: 10 * time.Second}

const userAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15"

// FetchLink downloads the head of a page and its preview image.
func FetchLink(ctx context.Context, raw string) (LinkInfo, error) {
	base, err := url.Parse(raw)
	if err != nil {
		return LinkInfo{}, err
	}
	body, ctype, err := get(ctx, raw, 2<<20, "text/html,application/xhtml+xml")
	if err != nil {
		return LinkInfo{}, err
	}
	if !strings.Contains(ctype, "html") {
		if strings.HasPrefix(ctype, "image/") {
			return LinkInfo{Title: base.Host, Image: Thumbnail(body, thumbW, thumbH)}, nil
		}
		return LinkInfo{}, errors.New("capture: not a page")
	}
	r, err := charset.NewReader(strings.NewReader(string(body)), ctype)
	if err != nil {
		return LinkInfo{}, err
	}
	meta := parseHead(r)
	info := LinkInfo{
		Title:       firstOf(meta["og:title"], meta["twitter:title"], meta["title"]),
		Description: firstOf(meta["og:description"], meta["twitter:description"], meta["description"]),
	}
	if img := firstOf(meta["og:image"], meta["og:image:url"], meta["twitter:image"], meta["twitter:image:src"]); img != "" {
		if u, err := base.Parse(img); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
			if b, _, err := get(ctx, u.String(), 8<<20, "image/*"); err == nil {
				info.Image = Thumbnail(b, thumbW, thumbH)
			}
		}
	}
	return info, nil
}

func get(ctx context.Context, u string, limit int64, accept string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", accept)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	resp, err := linkClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, "", errors.New("capture: " + resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	return b, resp.Header.Get("Content-Type"), err
}

// parseHead reads the <title> and <meta> tags of a page, up to its body.
func parseHead(r io.Reader) map[string]string {
	out := map[string]string{}
	z := html.NewTokenizer(r)
	inTitle := false
	for {
		switch z.Next() {
		case html.ErrorToken:
			return out
		case html.StartTagToken, html.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			switch string(name) {
			case "body":
				return out
			case "title":
				inTitle = true
			case "meta":
				var key, content string
				for hasAttr {
					var k, v []byte
					k, v, hasAttr = z.TagAttr()
					switch strings.ToLower(string(k)) {
					case "property", "name":
						key = strings.ToLower(string(v))
					case "content":
						content = string(v)
					}
				}
				if key != "" && content != "" && out[key] == "" {
					out[key] = strings.TrimSpace(html.UnescapeString(content))
				}
			}
		case html.TextToken:
			if inTitle && out["title"] == "" {
				out["title"] = strings.Join(strings.Fields(string(z.Text())), " ")
			}
		case html.EndTagToken:
			if name, _ := z.TagName(); string(name) == "title" {
				inTitle = false
			}
		}
	}
}

func firstOf(vs ...string) string {
	for _, v := range vs {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}
