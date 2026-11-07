package funpay

import (
	"context"
	"fmt"
	"net/http"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

// Refresh загружает userId и csrf-token с главной страницы.
// Локаль клиента не меняется. Повтор этого запроса после ухода на логин не делается.
// Если разбор страницы не удался, уже записанная пара csrf и userId остаётся.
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
		return fmt.Errorf("%w: %v", ErrParse, err)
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
