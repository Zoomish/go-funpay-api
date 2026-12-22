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
// Price, Amount, Active, Title, BuyerPrices и Choices заполняются при чтении и сами в POST не подставляются.
// Пустой amount у существующего лота читается как 0, Fields["amount"] остаётся пустым.
type Offer struct {
	ID          int64
	Price       Money
	Amount      int64
	Active      bool
	Title       string
	BuyerPrices []BuyerPrice
	Fields      map[string]string
	Choices     map[string][]FieldChoice
}

// FieldChoice — пункт select на форме лота: value и подпись.
type FieldChoice struct {
	Value string
	Label string
}

// BuyerPrice — сумма для покупателя по одному способу оплаты на форме лота.
// Это не цена продавца в Price и не цена с витрины в PublicOffer.
type BuyerPrice struct {
	Method string
	Amount Money
}

// RaiseResult — пауза до следующего поднятия после успешного запроса.
type RaiseResult struct {
	NextWait time.Duration
}

// Offer читает форму редактирования лота.
func (c *Client) Offer(ctx context.Context, offerID int64) (Offer, error) {
	if offerID <= 0 {
		return Offer{}, fmt.Errorf("%w: offer id", ErrArgument)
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
	return c.readOffer(offerID, body)
}

func offerTitle(fields map[string]string) string {
	for _, name := range []string{"summary", "fields[summary][ru]", "fields[summary][en]"} {
		if title := strings.TrimSpace(fields[name]); title != "" {
			return title
		}
	}
	return ""
}

// SaveOffer сохраняет лот и не повторяет запрос.
// Уходят только Fields и csrf. Choices не отправляются.
// Нет сессии — [ErrSession]. Отказ площадки — [APIError].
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
	status, body, err := c.postForm(ctx, "/lots/offerSave", form)
	if err != nil {
		return err
	}
	return jsonAPIResult(status, body, c.goldenKey)
}

// Raise поднимает лоты игры и не повторяет запрос.
// gameID <= 0 или пустой список узлов — [ErrArgument]. Нет сессии — [ErrSession].
// Рано поднимать — [RaiseCooldownError]. Подъём не закончен — [ErrRaiseIncomplete]. Иной отказ площадки — [APIError].
func (c *Client) Raise(ctx context.Context, gameID int64, nodeIDs []int64) (RaiseResult, error) {
	if gameID <= 0 || len(nodeIDs) == 0 {
		return RaiseResult{}, fmt.Errorf("%w: raise ids", ErrArgument)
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
	_, body, err := c.postForm(ctx, "/lots/raise", form)
	if err != nil {
		return RaiseResult{}, err
	}
	parsed, err := parse.ParseRaise(body)
	if err != nil {
		return RaiseResult{}, c.parseErr(err)
	}
	if parsed.URL != "" {
		return RaiseResult{}, ErrRaiseIncomplete
	}
	if api := c.apiError(http.StatusOK, body); api != nil {
		if raiseCooldown(api.Message) {
			return RaiseResult{}, &RaiseCooldownError{Wait: raiseWait(parsed.Wait)}
		}
		return RaiseResult{}, api
	}
	return RaiseResult{NextWait: raiseWait(parsed.Wait)}, nil
}

func (c *Client) postForm(ctx context.Context, path string, form url.Values) (int, []byte, error) {
	header := make(http.Header)
	header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	header.Set("X-Requested-With", "XMLHttpRequest")
	status, _, body, _, err := c.do(ctx, request{
		method:     http.MethodPost,
		path:       path,
		header:     header,
		body:       []byte(form.Encode()),
		idempotent: false,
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

func raiseWait(seconds *int64) time.Duration {
	if seconds == nil || *seconds < 0 {
		return 0
	}
	return time.Duration(*seconds) * time.Second
}
