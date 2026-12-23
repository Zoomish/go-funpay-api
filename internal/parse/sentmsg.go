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

type Sent struct {
	ID            int64
	ChatID        int64
	Text          string
	ResponseError string
	HasNode       bool
	HasText       bool
	Accepted      bool
}

func ParseSent(body []byte, chatID int64) (Sent, error) {
	return ParseSentNode(body, chatID, "")
}

func ParseSentNode(body []byte, chatID int64, nodeName string) (Sent, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil {
		return Sent{}, fmt.Errorf("%w: json", errChat)
	}
	var sent Sent
	if raw, ok := top["response"]; ok {
		trim := bytes.TrimSpace(raw)
		if len(trim) > 0 && trim[0] == '{' {
			msg, bad := responseError(raw)
			if bad {
				sent.ResponseError = msg
				return sent, nil
			}
			sent.Accepted = true
		}
	}
	var doc struct {
		Objects []struct {
			Type string          `json:"type"`
			Data json.RawMessage `json:"data"`
		} `json:"objects"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return Sent{}, fmt.Errorf("%w: json", errChat)
	}
	for _, obj := range doc.Objects {
		if obj.Type != "chat_node" {
			continue
		}
		nodeID, html, ok, err := sentNode(obj.Data, chatID, nodeName)
		if err != nil {
			return Sent{}, err
		}
		if !ok {
			continue
		}
		if chatID <= 0 && nodeID > 0 {
			chatID = nodeID
		}
		if nodeID > 0 {
			sent.ChatID = nodeID
		}
		text, found := chatMsgText(html)
		text = strings.TrimSpace(text)
		if found && text != "" && sent.Text == "" {
			sent.Text = text
			sent.HasText = true
		}
	}
	if mark, ok := sentBookmark(doc.Objects, chatID); ok {
		sent.ID = mark.MessageID
		if mark.HasText {
			sent.Text = mark.Text
			sent.HasText = true
		}
	}
	if sent.ChatID == 0 && chatID > 0 {
		sent.ChatID = chatID
	}
	return sent, nil
}

func sentBookmark(objects []struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}, chatID int64) (Bookmark, bool) {
	for _, obj := range objects {
		if obj.Type != "chat_bookmarks" {
			continue
		}
		var data struct {
			HTML *string `json:"html"`
		}
		if json.Unmarshal(obj.Data, &data) != nil || data.HTML == nil {
			continue
		}
		marks, err := ParseBookmarks([]byte(*data.HTML))
		if err != nil {
			continue
		}
		for _, mark := range marks {
			if mark.ID == chatID && mark.MessageID > 0 {
				return mark, true
			}
		}
	}
	return Bookmark{}, false
}

func responseError(raw json.RawMessage) (string, bool) {
	var resp struct {
		Error json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", false
	}
	val := bytes.TrimSpace(resp.Error)
	if len(val) == 0 || string(val) == "null" || string(val) == "false" {
		return "", false
	}
	var text string
	if err := json.Unmarshal(val, &text); err == nil {
		text = strings.TrimSpace(text)
		if text == "" {
			return "", false
		}
		return text, true
	}
	if string(val) == "true" {
		return "true", true
	}
	return strings.TrimSpace(string(val)), true
}

func sentNode(raw json.RawMessage, chatID int64, nodeName string) (int64, string, bool, error) {
	var data struct {
		Node struct {
			ID   json.RawMessage `json:"id"`
			Name string          `json:"name"`
		} `json:"node"`
		Messages []struct {
			ID   json.RawMessage `json:"id"`
			HTML string          `json:"html"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		return 0, "", false, fmt.Errorf("%w: node", errChat)
	}
	nodeID, err := jsonInt(data.Node.ID)
	matched := err == nil && chatID > 0 && nodeID == chatID
	if !matched && nodeName != "" && strings.TrimSpace(data.Node.Name) == nodeName {
		matched = true
	}
	if !matched {
		return 0, "", false, nil
	}
	if err != nil {
		nodeID = 0
	}
	if len(data.Messages) == 0 {
		return 0, "", true, fmt.Errorf("%w: messages", errChat)
	}
	last := data.Messages[len(data.Messages)-1]
	if _, err := jsonInt(last.ID); err != nil {
		return 0, "", true, fmt.Errorf("%w: id", errChat)
	}
	return nodeID, last.HTML, true, nil
}

func jsonInt(raw json.RawMessage) (int64, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return 0, fmt.Errorf("%w: id", errChat)
	}
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return 0, err
		}
		return strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	}
	return strconv.ParseInt(string(raw), 10, 64)
}

func chatMsgText(fragment string) (string, bool) {
	z := htmlparser.NewTokenizer(strings.NewReader(fragment))
	var buf strings.Builder
	depth := 0
	found := false
	for {
		switch z.Next() {
		case htmlparser.ErrorToken:
			if z.Err() != io.EOF || !found {
				return "", false
			}
			return strings.TrimSpace(buf.String()), true
		case htmlparser.TextToken:
			if depth > 0 {
				buf.Write(z.Text())
			}
		case htmlparser.StartTagToken, htmlparser.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			attrs := tagAttrs(z, hasAttr)
			if depth > 0 {
				depth++
				continue
			}
			if string(name) == "div" && hasClass(attrs["class"], "chat-msg-text") {
				found = true
				depth = 1
			}
		case htmlparser.EndTagToken:
			if depth == 0 {
				continue
			}
			depth--
		}
	}
}
