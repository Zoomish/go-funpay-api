package parse

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"

	htmlparser "golang.org/x/net/html"
)

var (
	errOrder = errors.New("order")
	errPage  = errors.New("page")
)

type TradeOrder struct {
	ID       string
	User     string
	Status   string
	Price    Sum
	HasPrice bool
}

func ParseTrade(body []byte) ([]TradeOrder, string, error) {
	z := htmlparser.NewTokenizer(bytes.NewReader(body))
	var items []TradeOrder
	var item *TradeOrder
	itemDepth := 0
	field := ""
	fieldDepth := 0
	var buf strings.Builder
	sawFrame := false
	sawShell := false
	sawUser := false
	cont := ""
	for {
		tt := z.Next()
		switch tt {
		case htmlparser.ErrorToken:
			if z.Err() != io.EOF {
				return nil, "", fmt.Errorf("%w: html", errOrder)
			}
			if item != nil {
				return nil, "", fmt.Errorf("%w: card", errOrder)
			}
			if !sawFrame {
				if sawShell && sawUser && len(items) == 0 {
					return []TradeOrder{}, cont, nil
				}
				return nil, "", fmt.Errorf("%w: list", errOrder)
			}
			return items, cont, nil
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
						if tag == "div" && hasClass(attrs["class"], "media-user-name") {
							field = "username"
							fieldDepth = 1
							buf.Reset()
							continue
						}
						fieldDepth++
						continue
					}
					if tag == "div" {
						switch {
						case hasClass(attrs["class"], "tc-user"):
							field = "user"
						case hasClass(attrs["class"], "tc-status"):
							field = "status"
						case hasClass(attrs["class"], "tc-price"):
							field = "price"
						default:
							continue
						}
						fieldDepth = 1
						buf.Reset()
					}
				}
				continue
			}
			if tag == "input" && attrs["name"] == "continue" && cont == "" {
				cont = strings.TrimSpace(attrs["value"])
			}
			if tag == "body" {
				if _, ok := attrs["data-app-data"]; ok {
					sawShell = true
				}
			}
			if tag == "div" && hasClass(attrs["class"], "user-link-name") {
				sawUser = true
			}
			if tag == "div" && hasClass(attrs["class"], "dyn-table") {
				sawFrame = true
			}
			if tag == "a" && hasClass(attrs["class"], "tc-item") {
				id := tradeID(attrs)
				if id == "" {
					return nil, "", fmt.Errorf("%w: id", errOrder)
				}
				item = &TradeOrder{ID: id}
				itemDepth = 1
			}
		case htmlparser.EndTagToken:
			if item == nil {
				continue
			}
			if field != "" {
				fieldDepth--
				if fieldDepth == 0 {
					text := strings.TrimSpace(buf.String())
					switch field {
					case "user":
						if item.User == "" {
							item.User = text
						}
					case "username":
						item.User = text
					case "status":
						item.Status = text
					case "price":
						if text != "" {
							sum, err := ParseDisplay(text)
							if err != nil {
								return nil, "", err
							}
							item.Price = sum
							item.HasPrice = true
						}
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

func tradeID(attrs map[string]string) string {
	if id := strings.TrimSpace(strings.TrimPrefix(attrs["data-order"], "#")); id != "" {
		return id
	}
	href := strings.TrimSpace(attrs["href"])
	if href == "" {
		return ""
	}
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	if id := strings.TrimSpace(u.Query().Get("id")); id != "" {
		return strings.TrimPrefix(id, "#")
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) == 0 {
		return ""
	}
	last := parts[len(parts)-1]
	if last == "" || last == "orders" {
		return ""
	}
	return last
}

type FilterField struct {
	Name    string
	Label   string
	Options []FilterOption
}

type FilterOption struct {
	Value string
	Text  string
}

func ParseOrderFilters(body []byte) []FilterField {
	z := htmlparser.NewTokenizer(bytes.NewReader(body))
	var fields []FilterField
	var label string
	var field *FilterField
	var option *FilterOption
	depth := 0
	labelDepth := 0
	var buf strings.Builder
	for {
		tt := z.Next()
		switch tt {
		case htmlparser.ErrorToken:
			return fields
		case htmlparser.TextToken:
			if labelDepth > 0 || option != nil {
				buf.Write(z.Text())
			}
		case htmlparser.StartTagToken, htmlparser.SelfClosingTagToken:
			name, has := z.TagName()
			attrs := tagAttrs(z, has)
			tag := string(name)
			switch {
			case tag == "label" && labelDepth == 0 && field == nil:
				labelDepth = 1
				buf.Reset()
			case tag == "select" && field == nil && strings.TrimSpace(attrs["name"]) != "":
				field = &FilterField{Name: strings.TrimSpace(attrs["name"]), Label: strings.TrimSpace(label)}
				depth = 1
			case tag == "option" && field != nil && option == nil:
				option = &FilterOption{Value: attrs["value"]}
				buf.Reset()
				depth++
			case tag == "input" && field == nil && strings.TrimSpace(attrs["name"]) != "":
				fields = append(fields, FilterField{Name: strings.TrimSpace(attrs["name"]), Label: strings.TrimSpace(label)})
			default:
				if labelDepth > 0 && opensScope(tt, tag) {
					labelDepth++
				}
				if field != nil && option == nil && opensScope(tt, tag) {
					depth++
				}
			}
		case htmlparser.EndTagToken:
			name, _ := z.TagName()
			tag := string(name)
			switch tag {
			case "label":
				if labelDepth > 0 {
					labelDepth--
					if labelDepth == 0 {
						label = strings.TrimSpace(buf.String())
					}
				}
			case "option":
				if option != nil {
					option.Text = strings.TrimSpace(buf.String())
					field.Options = append(field.Options, *option)
					option = nil
					depth--
				}
			case "select":
				if field != nil {
					depth--
					if depth == 0 {
						fields = append(fields, *field)
						field = nil
						label = ""
					}
				}
			default:
				if labelDepth > 0 {
					labelDepth--
				}
				if field != nil && option == nil && depth > 0 {
					depth--
				}
			}
		}
	}
}
