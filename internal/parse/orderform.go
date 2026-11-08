package parse

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	htmlparser "golang.org/x/net/html"
)

func BuyForm(body []byte) (string, map[string]string, error) {
	return readForm(body, func(attrs map[string]string) bool {
		return strings.Contains(attrs["action"], "orders/new")
	})
}

func PayForm(body []byte) (string, map[string]string, error) {
	return readForm(body, func(attrs map[string]string) bool {
		return hasClass(attrs["class"], "js-form-payment")
	})
}

func CompleteForm(body []byte) (string, map[string]string, error) {
	action, fields, err := readForm(body, func(attrs map[string]string) bool {
		return strings.Contains(attrs["action"], "orders/complete")
	})
	if err != nil {
		return "", nil, err
	}
	if strings.TrimSpace(fields["csrf_token"]) == "" || strings.TrimSpace(fields["id"]) == "" {
		return "", nil, fmt.Errorf("%w: form", errPage)
	}
	return action, fields, nil
}

func FormAction(body []byte) (string, error) {
	action, _, err := readForm(body, func(map[string]string) bool { return true })
	return action, err
}

func readForm(body []byte, match func(map[string]string) bool) (string, map[string]string, error) {
	z := htmlparser.NewTokenizer(bytes.NewReader(body))
	var (
		inForm     bool
		action     string
		fields     map[string]string
		selectName string
		first      string
		picked     bool
	)
	for {
		tt := z.Next()
		switch tt {
		case htmlparser.ErrorToken:
			if z.Err() != io.EOF {
				return "", nil, fmt.Errorf("%w: html", errPage)
			}
			if !inForm {
				return "", nil, fmt.Errorf("%w: form", errPage)
			}
			return action, fields, nil
		case htmlparser.StartTagToken, htmlparser.SelfClosingTagToken:
			name, has := z.TagName()
			attrs := tagAttrs(z, has)
			tag := string(name)
			if tag == "form" && match(attrs) {
				inForm = true
				action = attrs["action"]
				fields = map[string]string{}
			}
			if !inForm {
				continue
			}
			switch tag {
			case "input":
				if attrs["name"] == "" || strings.EqualFold(attrs["type"], "submit") {
					break
				}
				if strings.EqualFold(attrs["type"], "checkbox") || strings.EqualFold(attrs["type"], "radio") {
					if _, ok := attrs["checked"]; ok {
						fields[attrs["name"]] = attrs["value"]
					}
					break
				}
				fields[attrs["name"]] = attrs["value"]
			case "select":
				selectName = attrs["name"]
				first = ""
				picked = false
			case "option":
				if selectName == "" {
					break
				}
				if first == "" {
					first = attrs["value"]
				}
				if _, ok := attrs["selected"]; ok {
					fields[selectName] = attrs["value"]
					picked = true
				}
			}
		case htmlparser.EndTagToken:
			tname, _ := z.TagName()
			switch string(tname) {
			case "select":
				if inForm && selectName != "" && !picked {
					fields[selectName] = first
				}
				selectName = ""
			case "form":
				if inForm {
					return action, fields, nil
				}
			}
		}
	}
}
