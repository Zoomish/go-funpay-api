package funpay

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	htmlparser "golang.org/x/net/html"
)

// Buy создаёт заказ на лот. Запрос не повторяется.
// Это оплата: метод не списывает деньги сам по себе повторно и не прячет вызов внутри опроса.
func (c *Client) Buy(ctx context.Context, offerID, amount int64, method, player string) error {
	method = strings.TrimSpace(method)
	player = strings.TrimSpace(player)
	if offerID <= 0 || amount <= 0 || method == "" {
		return fmt.Errorf("%w: buy", ErrArgument)
	}
	csrf, err := c.csrfToken()
	if err != nil {
		return err
	}
	form := url.Values{}
	form.Set("csrf_token", csrf)
	form.Set("offer_id", strconv.FormatInt(offerID, 10))
	form.Set("amount", strconv.FormatInt(amount, 10))
	form.Set("method", method)
	if player != "" {
		form.Set("player", player)
	}
	status, body, err := c.postForm(ctx, "/orders/new", form, false)
	if err != nil {
		return err
	}
	trim := bytes.TrimSpace(body)
	if len(trim) > 0 && trim[0] == '{' {
		return jsonAPIResult(status, body, c.goldenKey)
	}
	if text := dangerText(body); text != "" {
		return &APIError{Status: status, Message: redact(c.goldenKey, text)}
	}
	return nil
}

func dangerText(body []byte) string {
	z := htmlparser.NewTokenizer(bytes.NewReader(body))
	var buf strings.Builder
	depth := 0
	for {
		switch z.Next() {
		case htmlparser.ErrorToken:
			return strings.TrimSpace(buf.String())
		case htmlparser.TextToken:
			if depth > 0 {
				buf.Write(z.Text())
			}
		case htmlparser.StartTagToken:
			name, has := z.TagName()
			class := ""
			if has {
				for {
					k, v, more := z.TagAttr()
					if string(k) == "class" {
						class = string(v)
					}
					if !more {
						break
					}
				}
			}
			if depth > 0 {
				depth++
				continue
			}
			if string(name) == "div" && strings.Contains(class, "alert-danger") {
				depth = 1
				buf.Reset()
			}
		case htmlparser.EndTagToken:
			if depth == 0 {
				continue
			}
			depth--
			if depth == 0 {
				return strings.TrimSpace(buf.String())
			}
		}
	}
}
