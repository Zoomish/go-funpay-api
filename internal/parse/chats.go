package parse

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	htmlparser "golang.org/x/net/html"
)

var errChat = errors.New("chat")

type Bookmark struct {
	ID        int64
	MessageID int64
	Author    string
	Text      string
	HasText   bool
}

func ParseBookmarks(fragment []byte) ([]Bookmark, error) {
	if strings.TrimSpace(string(fragment)) == "" {
		return nil, fmt.Errorf("%w: html", errChat)
	}
	z := htmlparser.NewTokenizer(bytes.NewReader(fragment))
	var items []Bookmark
	var item *Bookmark
	itemDepth := 0
	field := ""
	fieldDepth := 0
	var buf strings.Builder
	sawList := false
	for {
		tt := z.Next()
		switch tt {
		case htmlparser.ErrorToken:
			if z.Err() != io.EOF {
				return nil, fmt.Errorf("%w: html", errChat)
			}
			if !sawList {
				return nil, fmt.Errorf("%w: list", errChat)
			}
			return items, nil
		case htmlparser.TextToken:
			if field != "" {
				buf.Write(z.Text())
			}
		case htmlparser.StartTagToken, htmlparser.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			attrs := tagAttrs(z, hasAttr)
			tag := string(name)
			if item != nil {
				if opensScope(tt, tag) {
					itemDepth++
					if field != "" {
						fieldDepth++
						continue
					}
					switch {
					case tag == "div" && hasClass(attrs["class"], "contact-item-message"):
						field = "text"
						fieldDepth = 1
						buf.Reset()
					case tag == "div" && hasClass(attrs["class"], "media-user-name"):
						field = "author"
						fieldDepth = 1
						buf.Reset()
					}
				}
				continue
			}
			if tag == "div" && hasClass(attrs["class"], "contact-list") {
				sawList = true
			}
			if tag == "a" && hasClass(attrs["class"], "contact-item") {
				id, msgID, err := bookmarkIDs(attrs)
				if err != nil {
					return nil, err
				}
				item = &Bookmark{ID: id, MessageID: msgID}
				itemDepth = 1
			}
		case htmlparser.EndTagToken:
			if item == nil {
				continue
			}
			if field != "" {
				fieldDepth--
				if fieldDepth == 0 {
					text := buf.String()
					switch field {
					case "text":
						item.Text = strings.TrimSpace(text)
						item.HasText = strings.TrimSpace(text) != ""
					case "author":
						item.Author = strings.TrimSpace(text)
					}
					field = ""
					buf.Reset()
				}
			}
			itemDepth--
			if itemDepth == 0 {
				items = append(items, *item)
				item = nil
			}
		}
	}
}

func bookmarkIDs(attrs map[string]string) (int64, int64, error) {
	id, err := requiredInt(attrs, "data-id")
	if err != nil {
		return 0, 0, err
	}
	if id <= 0 {
		return 0, 0, fmt.Errorf("%w: data-id", errChat)
	}
	msgID, err := requiredInt(attrs, "data-node-msg")
	if err != nil {
		return 0, 0, err
	}
	if msgID < 0 {
		return 0, 0, fmt.Errorf("%w: data-node-msg", errChat)
	}
	return id, msgID, nil
}

func requiredInt(attrs map[string]string, key string) (int64, error) {
	raw, ok := attrs[key]
	if !ok || strings.TrimSpace(raw) == "" {
		return 0, fmt.Errorf("%w: %s", errChat, key)
	}
	n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %s", errChat, key)
	}
	return n, nil
}
