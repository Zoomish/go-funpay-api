package funpay

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

// NewOffer читает пустую форму лота раздела nodeID.
// Пустая цена остаётся нулём в Minor, валюта берётся с пометки у поля.
func (c *Client) NewOffer(ctx context.Context, nodeID int64) (Offer, error) {
	if nodeID <= 0 {
		return Offer{}, fmt.Errorf("%w: node id", ErrArgument)
	}
	if _, err := c.csrfToken(); err != nil {
		return Offer{}, err
	}
	query := url.Values{}
	query.Set("node", strconv.FormatInt(nodeID, 10))
	_, _, body, _, err := c.do(ctx, request{
		method:     http.MethodGet,
		path:       "/lots/offerEdit",
		query:      query,
		idempotent: true,
	})
	if err != nil {
		return Offer{}, err
	}
	return offerFromForm(0, body)
}

// DeleteOffer помечает лот удалённым тем же POST, что и сохранение.
// Запрос не повторяется. В Fields вызывающего deleted не записывается.
func (c *Client) DeleteOffer(ctx context.Context, offer Offer) error {
	if len(offer.Fields) == 0 || strings.TrimSpace(offer.Fields["offer_id"]) == "" {
		return fmt.Errorf("%w: offer", ErrArgument)
	}
	csrf, err := c.csrfToken()
	if err != nil {
		return err
	}
	form := url.Values{}
	for key, value := range offer.Fields {
		form.Set(key, value)
	}
	form.Set("deleted", "1")
	form.Set("csrf_token", csrf)
	status, body, err := c.postForm(ctx, "/lots/offerSave", form, false)
	if err != nil {
		return err
	}
	return jsonAPIResult(status, body, c.goldenKey)
}

func offerFromForm(fallback int64, body []byte) (Offer, error) {
	form, err := parse.ParseOfferForm(body)
	if err != nil {
		return Offer{}, fmt.Errorf("%w: %v", ErrParse, err)
	}
	rawPrice := strings.TrimSpace(form.Fields["price"])
	var minor int64
	if rawPrice == "" {
		if fallback > 0 {
			return Offer{}, fmt.Errorf("%w: price", ErrParse)
		}
	} else {
		price, err := parse.ParseDecimal(rawPrice, form.Currency)
		if err != nil {
			return Offer{}, fmt.Errorf("%w: %v", ErrParse, err)
		}
		minor = price.Minor
	}
	amount, err := strconv.ParseInt(strings.TrimSpace(form.Fields["amount"]), 10, 64)
	if err != nil {
		if fallback > 0 {
			return Offer{}, fmt.Errorf("%w: amount", ErrParse)
		}
		amount = 0
	}
	id := fallback
	if raw := strings.TrimSpace(form.Fields["offer_id"]); raw != "" {
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n > 0 {
			id = n
		}
	}
	return Offer{
		ID:     id,
		Price:  Money{Minor: minor, Currency: form.Currency},
		Amount: amount,
		Active: form.Fields["active"] == "on",
		Title:  offerTitle(form.Fields),
		Fields: form.Fields,
	}, nil
}
