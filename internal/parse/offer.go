package parse

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	htmlparser "golang.org/x/net/html"
)

var errOffer = errors.New("offer")

type OfferForm struct {
	Fields   map[string]string
	Currency string
}

type RaiseBody struct {
	Wait      *int64
	URL       string
	ErrorText string
	HasError  bool
}

func ParseOfferForm(body []byte) (OfferForm, error) {
	z := htmlparser.NewTokenizer(bytes.NewReader(body))
	fields := make(map[string]string)
	var (
		inForm       bool
		textareaName string
		textareaBuf  strings.Builder
		selectName   string
		optionValue  string
		optionPick   bool
		optionBuf    strings.Builder
		inFeedback   bool
		feedbackBuf  strings.Builder
		currencyRaw  string
		groups       []formGroup
		sawForm      bool
	)
	for {
		tt := z.Next()
		switch tt {
		case htmlparser.ErrorToken:
			if z.Err() != io.EOF {
				return OfferForm{}, fmt.Errorf("%w: html", errOffer)
			}
			if !sawForm {
				return OfferForm{}, fmt.Errorf("%w: form", errOffer)
			}
			currency, ok := currencySymbol(currencyRaw)
			if !ok {
				return OfferForm{}, fmt.Errorf("%w: currency", errOffer)
			}
			if _, ok := fields["price"]; !ok {
				return OfferForm{}, fmt.Errorf("%w: price", errOffer)
			}
			return OfferForm{Fields: fields, Currency: currency}, nil
		case htmlparser.TextToken:
			switch {
			case textareaName != "":
				textareaBuf.Write(z.Text())
			case selectName != "" && optionPick:
				optionBuf.Write(z.Text())
			case inFeedback:
				feedbackBuf.Write(z.Text())
			}
		case htmlparser.StartTagToken, htmlparser.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			attrs := tagAttrs(z, hasAttr)
			tag := string(name)
			if !inForm {
				if tag == "form" && hasClass(attrs["class"], "form-offer-editor") {
					inForm = true
					sawForm = true
				}
				continue
			}
			if len(groups) > 0 && opensScope(tt, tag) {
				groups[len(groups)-1].depth++
			}
			if tag == "div" && hasClass(attrs["class"], "form-group") {
				groups = append(groups, formGroup{depth: 1})
			}
			switch tag {
			case "input":
				addInput(fields, attrs)
				if attrs["name"] == "price" && len(groups) > 0 {
					groups[len(groups)-1].price = true
				}
			case "textarea":
				textareaName = attrs["name"]
				textareaBuf.Reset()
			case "select":
				selectName = attrs["name"]
			case "option":
				if selectName == "" {
					break
				}
				_, optionPick = attrs["selected"]
				optionValue = attrs["value"]
				optionBuf.Reset()
			case "span":
				if hasClass(attrs["class"], "form-control-feedback") {
					inFeedback = true
					feedbackBuf.Reset()
				}
			}
		case htmlparser.EndTagToken:
			if !inForm && !sawForm {
				continue
			}
			tname, _ := z.TagName()
			switch string(tname) {
			case "textarea":
				if textareaName != "" {
					fields[textareaName] = strings.TrimSpace(textareaBuf.String())
					textareaName = ""
				}
			case "option":
				if selectName != "" && optionPick {
					val := optionValue
					if val == "" {
						val = strings.TrimSpace(optionBuf.String())
					}
					fields[selectName] = val
				}
				optionPick = false
				optionValue = ""
			case "select":
				selectName = ""
			case "span":
				if inFeedback && currencyRaw == "" && inPriceGroup(groups) {
					if text := strings.TrimSpace(feedbackBuf.String()); text != "" {
						if _, ok := currencySymbol(text); ok {
							currencyRaw = text
						}
					}
				}
				inFeedback = false
			case "form":
				inForm = false
			}
			if string(tname) != "form" && len(groups) > 0 {
				groups[len(groups)-1].depth--
				if groups[len(groups)-1].depth == 0 {
					groups = groups[:len(groups)-1]
					if len(groups) > 0 {
						groups[len(groups)-1].depth--
					}
				}
			}
		}
	}
}

type formGroup struct {
	depth int
	price bool
}

func inPriceGroup(groups []formGroup) bool {
	return len(groups) > 0 && groups[len(groups)-1].price
}

func addInput(fields map[string]string, attrs map[string]string) {
	name := attrs["name"]
	if name == "" {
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

func currencySymbol(raw string) (string, bool) {
	switch strings.TrimSpace(raw) {
	case "₽":
		return "RUB", true
	case "$":
		return "USD", true
	case "€":
		return "EUR", true
	default:
		return "", false
	}
}

func ParseRaise(body []byte) (RaiseBody, error) {
	trim := bytes.TrimSpace(body)
	if len(trim) == 0 || trim[0] != '{' || !json.Valid(trim) {
		return RaiseBody{}, fmt.Errorf("%w: json", errOffer)
	}
	var doc struct {
		Wait  json.RawMessage `json:"wait"`
		URL   string          `json:"url"`
		Error json.RawMessage `json:"error"`
		Msg   string          `json:"msg"`
	}
	if err := json.Unmarshal(trim, &doc); err != nil {
		return RaiseBody{}, fmt.Errorf("%w: json", errOffer)
	}
	var out RaiseBody
	out.URL = strings.TrimSpace(doc.URL)
	if len(bytes.TrimSpace(doc.Wait)) > 0 && string(bytes.TrimSpace(doc.Wait)) != "null" {
		n, err := strconv.ParseInt(string(bytes.TrimSpace(doc.Wait)), 10, 64)
		if err != nil || n < 0 {
			return RaiseBody{}, fmt.Errorf("%w: wait", errOffer)
		}
		out.Wait = &n
	}
	text, bad := raiseError(doc.Error, doc.Msg)
	out.HasError = bad
	out.ErrorText = text
	return out, nil
}

func raiseError(raw json.RawMessage, msg string) (string, bool) {
	val := bytes.TrimSpace(raw)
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
		if strings.TrimSpace(msg) != "" {
			return strings.TrimSpace(msg), true
		}
		return "true", true
	}
	return strings.TrimSpace(string(val)), true
}
