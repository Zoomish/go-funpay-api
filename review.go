package funpay

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Review отправляет или меняет отзыв покупателя и не повторяет запрос.
// Пустой id, пустой текст или оценка вне 1..5 — [ErrArgument]. Нет сессии — [ErrSession]. Отказ площадки — [APIError].
func (c *Client) Review(ctx context.Context, orderID, text string, rating int) error {
	id := strings.TrimPrefix(strings.TrimSpace(orderID), "#")
	text = strings.TrimSpace(text)
	if id == "" {
		return fmt.Errorf("%w: order id", ErrArgument)
	}
	if text == "" {
		return fmt.Errorf("%w: text", ErrArgument)
	}
	if rating < 1 || rating > 5 {
		return fmt.Errorf("%w: rating", ErrArgument)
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
	status, body, err := c.postForm(ctx, "/orders/review", form)
	if err != nil {
		if status == http.StatusBadRequest {
			if api := c.apiError(status, body); api != nil {
				return api
			}
		}
		return err
	}
	return jsonAPIResult(status, body, c.goldenKey)
}

// DeleteReview удаляет отзыв заказа и не повторяет запрос.
// Пустой id — [ErrArgument]. Нет сессии — [ErrSession]. Отказ площадки — [APIError].
func (c *Client) DeleteReview(ctx context.Context, orderID string) error {
	id := strings.TrimPrefix(strings.TrimSpace(orderID), "#")
	if id == "" {
		return fmt.Errorf("%w: order id", ErrArgument)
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
	form.Set("csrf_token", csrf)
	form.Set("orderId", id)
	status, body, err := c.postForm(ctx, "/orders/reviewDelete", form)
	if err != nil {
		if status == http.StatusBadRequest {
			if api := c.apiError(status, body); api != nil {
				return api
			}
		}
		return err
	}
	return jsonAPIResult(status, body, c.goldenKey)
}

// ReplyReview отправляет ответ продавца на отзыв и не повторяет запрос.
// Пустой id или пустой текст — [ErrArgument]. Нет сессии — [ErrSession]. Отказ площадки — [APIError].
func (c *Client) ReplyReview(ctx context.Context, orderID, text string) error {
	id := strings.TrimPrefix(strings.TrimSpace(orderID), "#")
	text = strings.TrimSpace(text)
	if id == "" {
		return fmt.Errorf("%w: order id", ErrArgument)
	}
	if text == "" {
		return fmt.Errorf("%w: text", ErrArgument)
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
	form.Set("csrf_token", csrf)
	form.Set("orderId", id)
	status, body, err := c.postForm(ctx, "/orders/review", form)
	if err != nil {
		if status == http.StatusBadRequest {
			if api := c.apiError(status, body); api != nil {
				return api
			}
		}
		return err
	}
	return jsonAPIResult(status, body, c.goldenKey)
}
