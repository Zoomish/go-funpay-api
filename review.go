package funpay

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Review отправляет или меняет отзыв к заказу. Запрос не повторяется.
// Пустой текст, оценка вне 1..5 и пустой id — [ErrArgument] до сети.
func (c *Client) Review(ctx context.Context, orderID, text string, rating int) error {
	id := strings.TrimPrefix(strings.TrimSpace(orderID), "#")
	text = strings.TrimSpace(text)
	if id == "" || text == "" || rating < 1 || rating > 5 {
		return fmt.Errorf("%w: review", ErrArgument)
	}
	_, userID := c.session()
	if userID <= 0 {
		return ErrSession
	}
	csrf, err := c.csrfToken()
	if err != nil {
		return err
	}
	form := url.Values{}
	form.Set("authorId", strconv.FormatInt(userID, 10))
	form.Set("text", text)
	form.Set("rating", strconv.Itoa(rating))
	form.Set("csrf_token", csrf)
	form.Set("orderId", id)
	status, body, err := c.postForm(ctx, "/orders/review", form, false)
	if err != nil {
		if status == http.StatusBadRequest {
			if apiErr := c.jsonError(status, body); apiErr != nil {
				return apiErr
			}
		}
		return err
	}
	return jsonAPIResult(status, body, c.goldenKey)
}
