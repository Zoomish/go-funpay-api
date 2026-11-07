package funpay

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

// OwnOffer — свой лот в разделе. Цена здесь — цена продавца.
type OwnOffer struct {
	ID     int64
	Title  string
	Amount int64
	Price  Money
	Active bool
}

// Offers читает свои предложения раздела: GET /lots/{nodeID}/trade.
// Пустой список в кабинете — пустой срез. Страница без списка — [ErrParse].
// Неактивный лот остаётся в срезе, у него Active == false.
// nodeID <= 0 — [ErrArgument] до сети.
func (c *Client) Offers(ctx context.Context, nodeID int64) ([]OwnOffer, error) {
	if nodeID <= 0 {
		return nil, fmt.Errorf("%w: node id", ErrArgument)
	}
	_, _, body, _, err := c.do(ctx, request{
		method:     http.MethodGet,
		path:       "/lots/" + strconv.FormatInt(nodeID, 10) + "/trade",
		idempotent: true,
	})
	if err != nil {
		return nil, err
	}
	rows, err := parse.ParseMyOffers(body)
	if err != nil {
		return nil, c.parseErr(err)
	}
	out := make([]OwnOffer, 0, len(rows))
	for _, row := range rows {
		out = append(out, OwnOffer{
			ID:     row.ID,
			Title:  row.Title,
			Amount: row.Amount,
			Price:  Money{Minor: row.Price.Minor, Currency: row.Price.Currency},
			Active: row.Active,
		})
	}
	return out, nil
}
