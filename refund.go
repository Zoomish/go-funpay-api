package funpay

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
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
	return refundBody(status, body, c.goldenKey)
}

func refundOrderID(raw string) (string, error) {
	id := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if strings.TrimSpace(id) == "" {
		return "", fmt.Errorf("funpay: order id")
	}
	return id, nil
}

func refundBody(status int, body []byte, secret string) error {
	if status != http.StatusOK || !jsonObject(body) {
		return fmt.Errorf("%w: json", ErrParse)
	}
	var doc struct {
		Error  json.RawMessage `json:"error"`
		Errors json.RawMessage `json:"errors"`
		Msg    string          `json:"msg"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(body), &doc); err != nil {
		return fmt.Errorf("%w: json", ErrParse)
	}
	if text, bad := refundProblem(doc.Error, doc.Msg); bad {
		return &APIError{Status: status, Message: redact(secret, text)}
	}
	if code, text, bad := jsonProblem(doc.Errors); bad {
		return &APIError{
			Status:  status,
			Code:    redact(secret, code),
			Message: redact(secret, text),
		}
	}
	return nil
}

func refundProblem(raw json.RawMessage, msg string) (string, bool) {
	val := bytes.TrimSpace(raw)
	if len(val) == 0 || string(val) == "null" || string(val) == "false" {
		return "", false
	}
	fallback := strings.TrimSpace(msg)
	var text string
	if err := json.Unmarshal(val, &text); err == nil {
		text = strings.TrimSpace(text)
		if text == "" {
			return "", false
		}
		if fallback != "" {
			return fallback, true
		}
		return text, true
	}
	if string(val) == "true" {
		if fallback != "" {
			return fallback, true
		}
		return "true", true
	}
	return "", false
}
