package funpay

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

// Buy создаёт заказ и не повторяет запросы.
// Читает форму лота, открывает подтверждение и отправляет оплату.
// Возвращает id заказа из формы ответа.
// Успех — JSON без error и без непустого errors, в котором есть эта форма.
// Доплата на странице подтверждения — [ErrInsufficientBalance]. Заказ при этом не создаётся.
// JSON без id и страница без текста alert-danger и без суммы доплаты — [ErrParse].
// Текст alert-danger — [APIError].
// offerID <= 0, amount <= 0 или пустой method — [ErrArgument].
func (c *Client) Buy(ctx context.Context, offerID, amount int64, method, player string) (string, error) {
	method = strings.TrimSpace(method)
	player = strings.TrimSpace(player)
	switch {
	case offerID <= 0:
		return "", fmt.Errorf("%w: offer id", ErrArgument)
	case amount <= 0:
		return "", fmt.Errorf("%w: amount", ErrArgument)
	case method == "":
		return "", fmt.Errorf("%w: method", ErrArgument)
	}
	_, _, page, _, err := c.do(ctx, request{
		method:     http.MethodGet,
		path:       "/lots/offer",
		query:      url.Values{"id": {strconv.FormatInt(offerID, 10)}},
		idempotent: true,
	})
	if err != nil {
		return "", err
	}
	action, fields, err := parse.BuyForm(page)
	if err != nil {
		return "", c.parseErr(err)
	}
	fields["offer_id"] = strconv.FormatInt(offerID, 10)
	fields["amount"] = strconv.FormatInt(amount, 10)
	fields["method"] = method
	if player != "" {
		fields["player"] = player
		if _, ok := fields["username"]; ok {
			fields["username"] = player
		}
	}
	path, err := c.formPath(action, "/orders/new")
	if err != nil {
		return "", err
	}
	status, body, err := c.postDocument(ctx, path, valuesOf(fields))
	if err != nil {
		return "", err
	}
	if jsonObject(body) {
		if err = jsonAPIResult(status, body, c.goldenKey); err != nil {
			return "", err
		}
		return "", fmt.Errorf("%w: buy", ErrParse)
	}
	text, err := parse.DangerText(body)
	if err != nil {
		return "", c.parseErr(err)
	}
	if text != "" {
		return "", &APIError{Status: status, Message: redact(c.goldenKey, text)}
	}
	payAction, payFields, err := parse.PayForm(body)
	if err != nil {
		return "", c.parseErr(err)
	}
	due, available, err := parse.ConfirmationPay(body)
	if err != nil {
		return "", c.parseErr(err)
	}
	if due.Minor > 0 {
		return "", &InsufficientBalanceError{
			Available: Money{Minor: available.Minor, Currency: available.Currency},
			Due:       Money{Minor: due.Minor, Currency: due.Currency},
		}
	}
	if player != "" {
		payFields["player"] = player
	}
	path, err = c.formPath(payAction, "/orders/new")
	if err != nil {
		return "", err
	}
	status, body, err = c.postForm(ctx, path, valuesOf(payFields))
	if err != nil {
		return "", err
	}
	return buyResult(status, body, c.goldenKey)
}

func buyResult(status int, body []byte, secret string) (string, error) {
	if jsonObject(body) {
		if err := jsonAPIResult(status, body, secret); err != nil {
			return "", err
		}
		id := paidOrderID(body)
		if id == "" {
			return "", fmt.Errorf("%w: buy", ErrParse)
		}
		return id, nil
	}
	text, err := parse.DangerText(body)
	if err != nil {
		return "", wrapParse(secret, err)
	}
	if text != "" {
		return "", &APIError{Status: status, Message: redact(secret, text)}
	}
	return "", fmt.Errorf("%w: buy", ErrParse)
}

func paidOrderID(body []byte) string {
	var doc struct {
		Form json.RawMessage `json:"form"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(body), &doc); err != nil {
		return ""
	}
	var form string
	if err := json.Unmarshal(bytes.TrimSpace(doc.Form), &form); err != nil {
		return ""
	}
	action, err := parse.FormAction([]byte(form))
	if err != nil {
		return ""
	}
	return orderIDFromPath(action)
}

func orderIDFromPath(action string) string {
	u, err := url.Parse(strings.TrimSpace(action))
	if err != nil {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i, part := range parts {
		if part != "orders" || i+1 >= len(parts) {
			continue
		}
		switch parts[i+1] {
		case "", "new", "complete", "refund", "trade", "review":
			return ""
		default:
			return parts[i+1]
		}
	}
	return ""
}

func (c *Client) postDocument(ctx context.Context, path string, form url.Values) (int, []byte, error) {
	header := make(http.Header)
	header.Set("Content-Type", "application/x-www-form-urlencoded")
	status, _, body, _, err := c.do(ctx, request{
		method:     http.MethodPost,
		path:       path,
		header:     header,
		body:       []byte(form.Encode()),
		idempotent: false,
	})
	return status, body, err
}

func (c *Client) formPath(action, fallback string) (string, error) {
	action = strings.TrimSpace(action)
	if action == "" {
		return fallback, nil
	}
	u, err := url.Parse(action)
	if err != nil || (u.IsAbs() && !strings.EqualFold(u.Host, c.baseURL.Host)) {
		return "", fmt.Errorf("%w: url", ErrParse)
	}
	if u.Path == "" {
		return fallback, nil
	}
	return u.Path, nil
}

func valuesOf(fields map[string]string) url.Values {
	form := make(url.Values, len(fields))
	for name, value := range fields {
		form.Set(name, value)
	}
	return form
}
