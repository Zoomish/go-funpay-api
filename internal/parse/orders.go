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

var errOrder = errors.New("order")

type TradeOrder struct {
	ID       string
	Buyer    string
	Status   string
	Price    Sum
	HasPrice bool
}

func ParseTrade(body []byte) ([]TradeOrder, error) {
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
	for {
		tt := z.Next()
		switch tt {
		case htmlparser.ErrorToken:
			if z.Err() != io.EOF {
				return nil, fmt.Errorf("%w: html", errOrder)
			}
			if !sawFrame {
				if sawShell && sawUser && len(items) == 0 {
					return []TradeOrder{}, nil
				}
				return nil, fmt.Errorf("%w: list", errOrder)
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
						if tag == "div" && hasClass(attrs["class"], "media-user-name") {
							field = "buyername"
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
							field = "buyer"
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
					return nil, fmt.Errorf("%w: id", errOrder)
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
					case "buyer":
						if item.Buyer == "" {
							item.Buyer = text
						}
					case "buyername":
						item.Buyer = text
					case "status":
						item.Status = text
					case "price":
						if text != "" {
							sum, err := ParseDisplay(text)
							if err != nil {
								return nil, err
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

func TradeContinue(body []byte) string {
	z := htmlparser.NewTokenizer(bytes.NewReader(body))
	for {
		tt := z.Next()
		switch tt {
		case htmlparser.ErrorToken:
			return ""
		case htmlparser.StartTagToken, htmlparser.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			if string(name) != "input" {
				continue
			}
			attrs := tagAttrs(z, hasAttr)
			if attrs["name"] == "continue" {
				return strings.TrimSpace(attrs["value"])
			}
		}
	}
}
