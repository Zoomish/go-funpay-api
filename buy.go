package funpay

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

// Buy создаёт заказ на лот. Запрос не повторяется.
// JSON без error — успех, JSON с error — [APIError].
// Не-JSON без непустого div.alert-danger — [ErrParse]: снятого маркера успеха нет.
// Непустой alert-danger — [APIError] с текстом баннера.
// offer id, amount и method проверяются до сети.
func (c *Client) Buy(ctx context.Context, offerID, amount int64, method, player string) error {
	method = strings.TrimSpace(method)
	player = strings.TrimSpace(player)
	switch {
	case offerID <= 0:
		return fmt.Errorf("%w: offer id", ErrArgument)
	case amount <= 0:
		return fmt.Errorf("%w: amount", ErrArgument)
	case method == "":
		return fmt.Errorf("%w: method", ErrArgument)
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
	status, body, err := c.postForm(ctx, "/orders/new", form)
	if err != nil {
		return err
	}
	trim := bytes.TrimSpace(body)
	if len(trim) > 0 && trim[0] == '{' {
		return jsonAPIResult(status, body, c.goldenKey)
	}
	text, err := parse.DangerText(body)
	if err != nil {
		return c.parseErr(err)
	}
	if text != "" {
		return &APIError{Status: status, Message: redact(c.goldenKey, text)}
	}
	return fmt.Errorf("%w: buy", ErrParse)
}
