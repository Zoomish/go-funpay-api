package funpay

import (
	"context"
	"errors"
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
	return c.readOffer(0, body)
}

// DeleteOffer помечает лот удалённым и не меняет Fields вызывающего. Запрос не повторяется.
// Лот узнаётся по ключу offer_id в Fields, Offer.ID не читается. Пустые Fields или пустой ключ — [ErrArgument].
// Нет сессии — [ErrSession]. Отказ площадки — [APIError].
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
	status, body, err := c.postForm(ctx, "/lots/offerSave", form)
	if err != nil {
		return err
	}
	return jsonAPIResult(status, body, c.goldenKey)
}

func (c *Client) readOffer(fallback int64, body []byte) (Offer, error) {
	offer, err := offerFromForm(fallback, body)
	if err != nil && !errors.Is(err, ErrParse) {
		return Offer{}, c.parseErr(err)
	}
	return offer, err
}

func offerFromForm(fallback int64, body []byte) (Offer, error) {
	form, err := parse.ParseOfferForm(body)
	if err != nil {
		return Offer{}, err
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
			return Offer{}, err
		}
		minor = price.Minor
	}
	rawAmount := strings.TrimSpace(form.Fields["amount"])
	var amount int64
	if rawAmount != "" {
		n, err := strconv.ParseInt(rawAmount, 10, 64)
		if err != nil {
			return Offer{}, fmt.Errorf("%w: amount", ErrParse)
		}
		amount = n
	}
	id := fallback
	if raw := strings.TrimSpace(form.Fields["offer_id"]); raw != "" {
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n > 0 {
			id = n
		}
	}
	rows, err := parse.ParseBuyerPrices(body)
	if err != nil {
		return Offer{}, err
	}
	return Offer{
		ID:          id,
		Price:       Money{Minor: minor, Currency: form.Currency},
		Amount:      amount,
		Active:      form.Fields["active"] == "on",
		Title:       offerTitle(form.Fields),
		BuyerPrices: buyerPrices(rows),
		Fields:      form.Fields,
		Choices:     fieldChoices(form.Choices),
	}, nil
}

func fieldChoices(src map[string][]parse.FieldChoice) map[string][]FieldChoice {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string][]FieldChoice, len(src))
	for name, list := range src {
		copied := make([]FieldChoice, len(list))
		for i, item := range list {
			copied[i] = FieldChoice{Value: item.Value, Label: item.Label}
		}
		out[name] = copied
	}
	return out
}

func buyerPrices(rows []parse.BuyerPrice) []BuyerPrice {
	if len(rows) == 0 {
		return nil
	}
	out := make([]BuyerPrice, 0, len(rows))
	for _, row := range rows {
		out = append(out, BuyerPrice{
			Method: row.Method,
			Amount: Money{Minor: row.Amount.Minor, Currency: row.Amount.Currency},
		})
	}
	return out
}
