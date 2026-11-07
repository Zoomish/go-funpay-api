package funpay

import (
	"context"
	"net/http"
)

// Touch открывает главную один раз. Цикл и паузу задаёт вызывающий.
func (c *Client) Touch(ctx context.Context) error {
	_, _, _, _, err := c.do(ctx, request{
		method:     http.MethodGet,
		path:       "/",
		idempotent: true,
	})
	return err
}
