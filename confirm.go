package funpay

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

// Confirm отправляет деньги продавцу и не повторяет запрос.
// Пустой id — [ErrArgument]. Ведущая `#` снимается.
// csrf и остальные поля берутся из формы на странице заказа.
// Успех — JSON без error и без непустого errors.
func (c *Client) Confirm(ctx context.Context, orderID string) error {
	id := strings.TrimPrefix(strings.TrimSpace(orderID), "#")
	if id == "" || strings.ContainsAny(id, "/?#") {
		return fmt.Errorf("%w: order id", ErrArgument)
	}
	_, _, page, _, err := c.do(ctx, request{
		method:     http.MethodGet,
		path:       "/orders/" + id + "/",
		idempotent: true,
	})
	if err != nil {
		return err
	}
	action, fields, err := parse.CompleteForm(page)
	if err != nil {
		return c.parseErr(err)
	}
	if fields["id"] != id {
		return fmt.Errorf("%w: order id", ErrParse)
	}
	path, err := c.formPath(action, "/orders/complete")
	if err != nil {
		return err
	}
	status, body, err := c.postForm(ctx, path, valuesOf(fields))
	if err != nil {
		return err
	}
	return jsonAPIResult(status, body, c.goldenKey)
}
