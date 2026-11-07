package funpay

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

// ChipForm — поля страницы фишек. Для сохранения источник правды это Fields.
type ChipForm struct {
	NodeID int64
	Fields map[string]string
}

// Chips читает форму фишек раздела nodeID.
func (c *Client) Chips(ctx context.Context, nodeID int64) (ChipForm, error) {
	if nodeID <= 0 {
		return ChipForm{}, fmt.Errorf("%w: node id", ErrArgument)
	}
	_, _, body, _, err := c.do(ctx, request{
		method:     http.MethodGet,
		path:       "/chips/" + strconv.FormatInt(nodeID, 10) + "/trade",
		idempotent: true,
	})
	if err != nil {
		return ChipForm{}, err
	}
	fields, err := parse.ParseChipFields(body)
	if err != nil {
		return ChipForm{}, c.parseErr(err)
	}
	return ChipForm{NodeID: nodeID, Fields: fields}, nil
}

// SaveChips сохраняет поля фишек. Запрос не повторяется.
func (c *Client) SaveChips(ctx context.Context, form ChipForm) error {
	if form.NodeID <= 0 {
		return fmt.Errorf("%w: node id", ErrArgument)
	}
	if len(form.Fields) == 0 {
		return fmt.Errorf("%w: fields", ErrArgument)
	}
	csrf, err := c.csrfToken()
	if err != nil {
		return err
	}
	body := url.Values{}
	for key, value := range form.Fields {
		body.Set(key, value)
	}
	body.Set("csrf_token", csrf)
	status, raw, err := c.postForm(ctx, "/chips/saveOffers", body)
	if err != nil {
		return err
	}
	return jsonAPIResult(status, raw, c.goldenKey)
}
