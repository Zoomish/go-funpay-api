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
	"time"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

// Offer — поля лота. Для сохранения источник правды это Fields.
// Price, Amount, Active и Title заполняются при чтении и сами в POST не подставляются.
type Offer struct {
	ID     int64
	Price  Money
	Amount int64
	Active bool
	Title  string
	Fields map[string]string
}

// RaiseResult — пауза до следующего поднятия после успешного запроса.
type RaiseResult struct {
	NextWait time.Duration
}

// Offer читает форму редактирования лота.
func (c *Client) Offer(ctx context.Context, offerID int64) (Offer, error) {
	if offerID <= 0 {
		return Offer{}, fmt.Errorf("funpay: offer id")
	}
	if _, err := c.csrfToken(); err != nil {
		return Offer{}, err
	}
	query := url.Values{}
	query.Set("offer", strconv.FormatInt(offerID, 10))
	_, _, body, _, err := c.do(ctx, request{
		method:     http.MethodGet,
		path:       "/lots/offerEdit",
		query:      query,
		idempotent: true,
	})
	if err != nil {
		return Offer{}, err
	}
	form, err := parse.ParseOfferForm(body)
	if err != nil {
		return Offer{}, fmt.Errorf("%w: %v", ErrParse, err)
	}
	price, err := parse.ParseDecimal(form.Fields["price"], form.Currency)
	if err != nil {
		return Offer{}, fmt.Errorf("%w: %v", ErrParse, err)
	}
	amount, err := strconv.ParseInt(strings.TrimSpace(form.Fields["amount"]), 10, 64)
	if err != nil {
		return Offer{}, fmt.Errorf("%w: amount", ErrParse)
	}
	id := offerID
	if raw := strings.TrimSpace(form.Fields["offer_id"]); raw != "" {
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n > 0 {
			id = n
		}
	}
	return Offer{
		ID:     id,
		Price:  Money{Minor: price.Minor, Currency: price.Currency},
		Amount: amount,
		Active: form.Fields["active"] == "on",
		Title:  form.Fields["summary"],
		Fields: form.Fields,
	}, nil
}

// SaveOffer отправляет Fields. csrf_token берётся из сессии.
// Успех только у JSON без error и errors.
func (c *Client) SaveOffer(ctx context.Context, offer Offer) error {
	csrf, err := c.csrfToken()
	if err != nil {
		return err
	}
	form := url.Values{}
	for key, value := range offer.Fields {
		form.Set(key, value)
	}
	form.Set("csrf_token", csrf)
	status, body, err := c.postForm(ctx, "/lots/offerSave", form, true)
	if err != nil {
		return err
	}
	if status != http.StatusOK || !jsonObject(body) {
		return fmt.Errorf("%w: json", ErrParse)
	}
	return nil
}

// Raise поднимает лоты игры. nodeIDs передаёт вызывающий.
func (c *Client) Raise(ctx context.Context, gameID int64, nodeIDs []int64) (RaiseResult, error) {
	if gameID <= 0 || len(nodeIDs) == 0 {
		return RaiseResult{}, fmt.Errorf("funpay: raise ids")
	}
	csrf, err := c.csrfToken()
	if err != nil {
		return RaiseResult{}, err
	}
	form := url.Values{}
	form.Set("game_id", strconv.FormatInt(gameID, 10))
	form.Set("node_id", strconv.FormatInt(nodeIDs[0], 10))
	form.Set("csrf_token", csrf)
	for _, id := range nodeIDs {
		form.Add("node_ids[]", strconv.FormatInt(id, 10))
	}
	_, body, err := c.postForm(ctx, "/lots/raise", form, false)
	if err != nil {
		return RaiseResult{}, err
	}
	parsed, err := parse.ParseRaise(body)
	if err != nil {
		return RaiseResult{}, fmt.Errorf("%w: %v", ErrParse, err)
	}
	if parsed.URL != "" {
		return RaiseResult{}, ErrRaiseIncomplete
	}
	if parsed.HasError {
		if raiseCooldown(parsed.ErrorText) {
			return RaiseResult{}, &RaiseCooldownError{Wait: raiseWait(parsed.Wait, parsed.ErrorText)}
		}
		return RaiseResult{}, &APIError{Status: http.StatusOK, Message: redact(c.goldenKey, parsed.ErrorText)}
	}
	return RaiseResult{NextWait: raiseWait(parsed.Wait, "")}, nil
}

func (c *Client) postForm(ctx context.Context, path string, form url.Values, expectJSON bool) (int, []byte, error) {
	header := make(http.Header)
	header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	header.Set("X-Requested-With", "XMLHttpRequest")
	status, _, body, _, err := c.do(ctx, request{
		method:     http.MethodPost,
		path:       path,
		header:     header,
		body:       []byte(form.Encode()),
		idempotent: false,
		expectJSON: expectJSON,
	})
	return status, body, err
}

func jsonObject(body []byte) bool {
	trim := bytes.TrimSpace(body)
	return len(trim) > 0 && trim[0] == '{' && json.Valid(trim)
}

func raiseCooldown(text string) bool {
	return strings.Contains(text, "Подождите") || strings.Contains(text, "Please wait") || strings.Contains(text, "Зачекайте")
}

func raiseWait(seconds *int64, text string) time.Duration {
	if seconds != nil {
		if *seconds < 0 {
			return 0
		}
		return time.Duration(*seconds) * time.Second
	}
	n := firstInt(text)
	if n < 0 {
		return 0
	}
	return time.Duration(n) * time.Second
}

func firstInt(s string) int64 {
	start := -1
	for i, r := range s {
		if r >= '0' && r <= '9' {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			n, err := strconv.ParseInt(s[start:i], 10, 64)
			if err != nil {
				return -1
			}
			return n
		}
	}
	if start < 0 {
		return -1
	}
	n, err := strconv.ParseInt(s[start:], 10, 64)
	if err != nil {
		return -1
	}
	return n
}
