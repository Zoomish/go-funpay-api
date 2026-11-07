package parse

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	htmlparser "golang.org/x/net/html"
)

func ParseChipFields(body []byte) (map[string]string, error) {
	if !bytes.Contains(body, []byte("saveOffers")) {
		return nil, fmt.Errorf("%w: form", errOffer)
	}
	z := htmlparser.NewTokenizer(bytes.NewReader(body))
	fields := map[string]string{}
	var area string
	var buf strings.Builder
	for {
		tt := z.Next()
		switch tt {
		case htmlparser.ErrorToken:
			if z.Err() != io.EOF {
				return nil, fmt.Errorf("%w: html", errOffer)
			}
			if len(fields) == 0 {
				return nil, fmt.Errorf("%w: fields", errOffer)
			}
			return fields, nil
		case htmlparser.TextToken:
			if area != "" {
				buf.Write(z.Text())
			}
		case htmlparser.StartTagToken, htmlparser.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			attrs := tagAttrs(z, hasAttr)
			tag := string(name)
			switch tag {
			case "input":
				addChipInput(fields, attrs)
			case "textarea":
				area = attrs["name"]
				buf.Reset()
			}
		case htmlparser.EndTagToken:
			tname, _ := z.TagName()
			if string(tname) == "textarea" && area != "" && keepChip(area) {
				fields[area] = strings.TrimSpace(buf.String())
				area = ""
			}
		}
	}
}

func addChipInput(fields map[string]string, attrs map[string]string) {
	name := attrs["name"]
	if !keepChip(name) {
		return
	}
	if strings.EqualFold(attrs["type"], "checkbox") {
		if _, ok := attrs["checked"]; ok {
			fields[name] = "on"
		}
		return
	}
	fields[name] = attrs["value"]
}

func keepChip(name string) bool {
	switch name {
	case "", "query", "viewport", "robots", "cc-option-analytics", "cc-option-essential":
		return false
	default:
		return true
	}
}
