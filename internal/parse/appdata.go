package parse

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"strconv"
	"strings"

	htmlparser "golang.org/x/net/html"
)

var errAppData = errors.New("app data")

type AppData struct {
	UserID int64
	CSRF   string
	Locale string
}

func ParseAppData(body []byte) (AppData, error) {
	raw, err := appDataAttr(body)
	if err != nil {
		return AppData{}, err
	}
	return decodeAppData(html.UnescapeString(raw))
}

func appDataAttr(body []byte) (string, error) {
	z := htmlparser.NewTokenizer(bytes.NewReader(body))
	for {
		switch z.Next() {
		case htmlparser.ErrorToken:
			if z.Err() == io.EOF {
				return "", fmt.Errorf("%w: missing", errAppData)
			}
			return "", fmt.Errorf("%w: html", errAppData)
		case htmlparser.StartTagToken, htmlparser.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			isBody := string(name) == "body"
			var raw string
			found := false
			if hasAttr {
				for {
					key, val, more := z.TagAttr()
					if isBody && string(key) == "data-app-data" {
						raw = string(val)
						found = true
					}
					if !more {
						break
					}
				}
			}
			if !isBody {
				continue
			}
			if !found || strings.TrimSpace(raw) == "" {
				return "", fmt.Errorf("%w: missing", errAppData)
			}
			return raw, nil
		}
	}
}

func decodeAppData(raw string) (AppData, error) {
	var payload struct {
		UserID json.RawMessage `json:"userId"`
		CSRF   string          `json:"csrf-token"`
		Locale string          `json:"locale"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return AppData{}, fmt.Errorf("%w: json", errAppData)
	}
	id, err := parseUserID(payload.UserID)
	if err != nil || id <= 0 {
		return AppData{}, fmt.Errorf("%w: user id", errAppData)
	}
	csrf := strings.TrimSpace(payload.CSRF)
	if csrf == "" {
		return AppData{}, fmt.Errorf("%w: csrf", errAppData)
	}
	return AppData{UserID: id, CSRF: csrf, Locale: payload.Locale}, nil
}

func parseUserID(raw json.RawMessage) (int64, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return 0, fmt.Errorf("%w: user id", errAppData)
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
