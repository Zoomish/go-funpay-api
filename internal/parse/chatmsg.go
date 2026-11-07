package parse

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	htmlparser "golang.org/x/net/html"
)

type ChatLine struct {
	ID      int64
	Author  string
	Text    string
	Time    string
	HasText bool
	Image   bool
}

func ParseChatPage(body []byte) ([]ChatLine, error) {
	if !bytes.Contains(body, []byte("chat-message-list")) && !bytes.Contains(body, []byte("chat-msg-item")) {
		return nil, fmt.Errorf("%w: list", errChat)
	}
	return chatItems(body)
}

func ParseChatHistory(body []byte) ([]ChatLine, bool, error) {
	trim := bytes.TrimSpace(body)
	if len(trim) == 0 || trim[0] != '{' || !json.Valid(trim) {
		return nil, false, fmt.Errorf("%w: json", errChat)
	}
	var doc struct {
		Chat *struct {
			Messages []struct {
				HTML string `json:"html"`
			} `json:"messages"`
			HasHistory bool `json:"hasHistory"`
		} `json:"chat"`
	}
	if err := json.Unmarshal(trim, &doc); err != nil || doc.Chat == nil {
		return nil, false, fmt.Errorf("%w: json", errChat)
	}
	var buf bytes.Buffer
	for _, msg := range doc.Chat.Messages {
		buf.WriteString(msg.HTML)
	}
	raw := bytes.TrimSpace(buf.Bytes())
	if len(raw) > 0 && !bytes.Contains(raw, []byte("chat-msg-item")) && !bytes.Contains(raw, []byte("chat-message-list")) {
		return nil, false, fmt.Errorf("%w: list", errChat)
	}
	lines, err := chatItems(raw)
	if err != nil {
		return nil, false, err
	}
	return lines, doc.Chat.HasHistory, nil
}

func chatItems(body []byte) ([]ChatLine, error) {
	z := htmlparser.NewTokenizer(bytes.NewReader(body))
	var items []ChatLine
	var cur *ChatLine
	var field string
	fieldDepth := 0
	var buf strings.Builder
	lastAuthor := ""
	flushAuthor := func() {
		text := strings.TrimSpace(buf.String())
		if text != "" {
			cur.Author = text
			lastAuthor = text
		}
		field = ""
		buf.Reset()
		fieldDepth = 0
	}
	for {
		tt := z.Next()
		switch tt {
		case htmlparser.ErrorToken:
			if z.Err() != io.EOF {
				return nil, fmt.Errorf("%w: html", errChat)
			}
			if cur != nil {
				items = append(items, *cur)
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
			if tag == "div" && hasClass(attrs["class"], "chat-msg-item") {
				if cur != nil {
					items = append(items, *cur)
				}
				cur = &ChatLine{ID: messageID(attrs["id"]), Author: lastAuthor}
				field = ""
				buf.Reset()
				fieldDepth = 0
				continue
			}
			if cur == nil {
				continue
			}
			if tag == "a" && hasClass(attrs["class"], "chat-img-link") {
				cur.Image = true
			}
			if field == "author" && opensScope(tt, tag) && !(tag == "a" && hasClass(attrs["class"], "chat-msg-author-link")) {
				flushAuthor()
			}
			if field != "" && opensScope(tt, tag) {
				fieldDepth++
				continue
			}
			switch {
			case tag == "a" && hasClass(attrs["class"], "chat-msg-author-link"):
				field = "author"
				fieldDepth = 1
				buf.Reset()
			case tag == "div" && hasClass(attrs["class"], "media-user-name") && strings.TrimSpace(cur.Author) == lastAuthor && field == "":
				field = "author"
				fieldDepth = 1
				buf.Reset()
			case tag == "div" && hasClass(attrs["class"], "chat-msg-date"):
				field = "time"
				fieldDepth = 1
				buf.Reset()
			case tag == "div" && hasClass(attrs["class"], "chat-msg-text"):
				field = "text"
				fieldDepth = 1
				buf.Reset()
			}
		case htmlparser.EndTagToken:
			if field == "" || cur == nil {
				continue
			}
			fieldDepth--
			if fieldDepth > 0 {
				continue
			}
			text := strings.TrimSpace(buf.String())
			switch field {
			case "author":
				if text != "" {
					cur.Author = text
					lastAuthor = text
				}
			case "time":
				cur.Time = text
			case "text":
				cur.Text = text
				cur.HasText = text != ""
			}
			field = ""
			buf.Reset()
		}
	}
}

func messageID(raw string) int64 {
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "message-")
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0
	}
	return n
}
