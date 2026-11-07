package parse

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"io"
	"strings"

	htmlparser "golang.org/x/net/html"
)

func ParseHome(body []byte) (Home, error) {
	raw, username, badge, err := scanHome(body)
	var home Home
	if strings.TrimSpace(raw) == "" {
		if err == nil {
			err = fmt.Errorf("%w: missing", errAppData)
		}
		return home, err
	}
	app, appErr := decodeAppData(html.UnescapeString(raw))
	if appErr != nil {
		return Home{}, appErr
	}
	home.App = app
	if err != nil {
		return home, err
	}
	username = strings.TrimSpace(username)
	if username == "" {
		return home, fmt.Errorf("%w: username", errHome)
	}
	sum, err := ParseDisplay(badge)
	if err != nil {
		return home, err
	}
	home.Username = username
	home.Badge = sum
	return home, nil
}

type Home struct {
	App      AppData
	Username string
	Badge    Sum
}

var errHome = errors.New("home")

func scanHome(body []byte) (raw, username, badge string, err error) {
	z := htmlparser.NewTokenizer(bytes.NewReader(body))
	var userBuf, badgeBuf strings.Builder
	var cur string
	depth := 0
	sawUser := false
	sawBadge := false
	for {
		tt := z.Next()
		switch tt {
		case htmlparser.ErrorToken:
			if z.Err() != io.EOF {
				return "", "", "", fmt.Errorf("%w: html", errHome)
			}
			if !sawUser {
				err = fmt.Errorf("%w: username", errHome)
			} else if !sawBadge {
				err = fmt.Errorf("%w: badge", errHome)
			}
			return raw, userBuf.String(), badgeBuf.String(), err
		case htmlparser.TextToken:
			switch cur {
			case "user":
				if strings.TrimSpace(userBuf.String()) != "" {
					break
				}
				userBuf.Write(z.Text())
			case "badge":
				badgeBuf.Write(z.Text())
			}
		case htmlparser.StartTagToken, htmlparser.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			attrs := tagAttrs(z, hasAttr)
			tag := string(name)
			if tag == "body" {
				if v, ok := attrs["data-app-data"]; ok {
					raw = v
				}
			}
			if cur != "" {
				if opensScope(tt, tag) {
					depth++
				}
				continue
			}
			switch {
			case tag == "div" && hasClass(attrs["class"], "user-link-name") && strings.TrimSpace(userBuf.String()) == "":
				cur = "user"
				depth = 1
				sawUser = true
			case tag == "span" && hasClass(attrs["class"], "badge") && hasClass(attrs["class"], "badge-balance"):
				cur = "badge"
				depth = 1
				sawBadge = true
			}
		case htmlparser.EndTagToken:
			if cur == "" {
				continue
			}
			depth--
			if depth == 0 {
				cur = ""
			}
		}
	}
}

func tagAttrs(z *htmlparser.Tokenizer, hasAttr bool) map[string]string {
	if !hasAttr {
		return nil
	}
	attrs := make(map[string]string)
	for {
		key, val, more := z.TagAttr()
		attrs[string(key)] = string(val)
		if !more {
			return attrs
		}
	}
}

func opensScope(tt htmlparser.TokenType, tag string) bool {
	return tt == htmlparser.StartTagToken && !voidElement(tag)
}

func voidElement(tag string) bool {
	switch tag {
	case "area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr":
		return true
	default:
		return false
	}
}

func hasClass(class, name string) bool {
	for _, item := range strings.Fields(class) {
		if item == name {
			return true
		}
	}
	return false
}
