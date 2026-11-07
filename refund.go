package funpay

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// Refund оформляет возврат заказа. Запрос не повторяется.
// Успех — JSON без error и без непустого errors.
func (c *Client) Refund(ctx context.Context, orderID string) error {
	id, err := refundOrderID(orderID)
	if err != nil {
		return err
	}
	csrf, err := c.csrfToken()
	if err != nil {
		return err
	}
	form := url.Values{}
	form.Set("id", id)
	form.Set("csrf_token", csrf)
	status, body, err := c.postForm(ctx, "/orders/refund", form, false)
	if err != nil {
		return err
	}
	return jsonAPIResult(status, body, c.goldenKey)
}

func refundOrderID(raw string) (string, error) {
	id := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if strings.TrimSpace(id) == "" {
		return "", fmt.Errorf("%w: order id", ErrArgument)
	}
	return id, nil
}
