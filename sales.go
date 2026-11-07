package funpay

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

// OrderList — страница заказов и курсор следующей.
// Пустой Next значит, что дальше страниц нет.
type OrderList struct {
	Orders []OrderCard
	Next   string
}

// Sales читает продажи. Пустой cursor — первая страница /orders/trade.
// Непустой cursor уходит как continue. Poll эту страницу не листает.
func (c *Client) Sales(ctx context.Context, cursor string) (OrderList, error) {
	return c.orderList(ctx, "/orders/trade", cursor)
}

// Purchases читает покупки с /orders/ тем же разбором карточек, что и продажи.
func (c *Client) Purchases(ctx context.Context, cursor string) (OrderList, error) {
	return c.orderList(ctx, "/orders/", cursor)
}

func (c *Client) orderList(ctx context.Context, path, cursor string) (OrderList, error) {
	var (
		body []byte
		err  error
	)
	if cursor == "" {
		_, _, body, _, err = c.do(ctx, request{
			method:     http.MethodGet,
			path:       path,
			idempotent: true,
		})
	} else {
		form := url.Values{}
		form.Set("continue", cursor)
		header := make(http.Header)
		header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
		_, _, body, _, err = c.do(ctx, request{
			method:     http.MethodPost,
			path:       path,
			header:     header,
			body:       []byte(form.Encode()),
			idempotent: true,
		})
	}
	if err != nil {
		return OrderList{}, err
	}
	orders, err := parse.ParseTrade(body)
	if err != nil {
		return OrderList{}, fmt.Errorf("%w: %v", ErrParse, err)
	}
	return OrderList{Orders: cardsFrom(orders), Next: parse.TradeContinue(body)}, nil
}

func cardsFrom(orders []parse.TradeOrder) []OrderCard {
	out := make([]OrderCard, 0, len(orders))
	for _, order := range orders {
		out = append(out, OrderCard{
			ID:       order.ID,
			Buyer:    order.Buyer,
			Status:   order.Status,
			Price:    Money{Minor: order.Price.Minor, Currency: order.Price.Currency},
			HasPrice: order.HasPrice,
		})
	}
	return out
}
