package funpay

import (
	"context"
	"net/http"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

// Refresh загружает сессию клиента с главной.
// Неудачный разбор не стирает уже записанную пару и возвращает [ErrParse].
func (c *Client) Refresh(ctx context.Context) error {
	_, _, body, _, err := c.do(ctx, request{
		method:             http.MethodGet,
		path:               "/",
		idempotent:         true,
		skipSessionRefresh: true,
	})
	if err != nil {
		return err
	}
	data, err := parse.ParseAppData(body)
	if err != nil {
		return c.parseErr(err)
	}
	c.setSession(data.CSRF, data.UserID)
	return nil
}

func (c *Client) csrfToken() (string, error) {
	csrf, _ := c.session()
	if csrf == "" {
		return "", ErrSession
	}
	return csrf, nil
}
