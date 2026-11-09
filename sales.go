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

// OrderList — страница заказов и курсор следующей.
// Пустой Next значит, что дальше страниц нет.
type OrderList struct {
	Orders []OrderCard
	Next   string
}

// OrderFilter — дополнительное поле фильтра заказов.
type OrderFilter struct {
	Name    string
	Label   string
	Options []OrderFilterOption
}

// OrderFilterOption — вариант поля фильтра.
type OrderFilterOption struct {
	Value string
	Text  string
}

// Sales читает продажи. Пустой cursor — первая страница, непустой — следующая.
func (c *Client) Sales(ctx context.Context, cursor string) (OrderList, error) {
	return c.orderList(ctx, "/orders/trade", cursor, nil)
}

// Purchases читает покупки. User на карточке — вторая сторона. Пустой cursor — первая страница.
func (c *Client) Purchases(ctx context.Context, cursor string) (OrderList, error) {
	return c.orderList(ctx, "/orders/", cursor, nil)
}

// OrderFilters читает дополнительные поля фильтра для игры и раздела.
// gameID или sectionID не больше нуля — [ErrArgument].
func (c *Client) OrderFilters(ctx context.Context, gameID, sectionID int64) ([]OrderFilter, error) {
	if gameID <= 0 || sectionID <= 0 {
		return nil, fmt.Errorf("%w: order filter", ErrArgument)
	}
	query := url.Values{}
	query.Set("game", strconv.FormatInt(gameID, 10))
	query.Set("section", strconv.FormatInt(sectionID, 10))
	_, _, body, _, err := c.do(ctx, request{
		method:     http.MethodGet,
		path:       "/orders/filters",
		query:      query,
		idempotent: true,
	})
	if err != nil {
		return nil, err
	}
	rows := parse.ParseOrderFilters(body)
	out := make([]OrderFilter, 0, len(rows))
	for _, row := range rows {
		item := OrderFilter{Name: row.Name, Label: row.Label, Options: make([]OrderFilterOption, 0, len(row.Options))}
		for _, option := range row.Options {
			item.Options = append(item.Options, OrderFilterOption{Value: option.Value, Text: option.Text})
		}
		out = append(out, item)
	}
	return out, nil
}

// FilterSales читает первую страницу продаж с фильтром игры и раздела.
// gameID не больше нуля — [ErrArgument]. sectionID ноль значит все разделы.
// fields — значения дополнительных полей из [OrderFilters].
func (c *Client) FilterSales(ctx context.Context, gameID, sectionID int64, fields map[string]string) (OrderList, error) {
	return c.filterOrders(ctx, "/orders/trade", gameID, sectionID, fields)
}

// FilterPurchases читает первую страницу покупок с тем же фильтром, что [FilterSales].
func (c *Client) FilterPurchases(ctx context.Context, gameID, sectionID int64, fields map[string]string) (OrderList, error) {
	return c.filterOrders(ctx, "/orders/", gameID, sectionID, fields)
}

func (c *Client) filterOrders(ctx context.Context, path string, gameID, sectionID int64, fields map[string]string) (OrderList, error) {
	if gameID <= 0 || sectionID < 0 {
		return OrderList{}, fmt.Errorf("%w: order filter", ErrArgument)
	}
	query := url.Values{}
	query.Set("game", strconv.FormatInt(gameID, 10))
	if sectionID > 0 {
		query.Set("section", strconv.FormatInt(sectionID, 10))
	}
	for name, value := range fields {
		name = strings.TrimSpace(name)
		if name == "" || name == "game" || name == "section" {
			continue
		}
		query.Set(name, value)
	}
	return c.orderList(ctx, path, "", query)
}

func (c *Client) orderList(ctx context.Context, path, cursor string, query url.Values) (OrderList, error) {
	var (
		body []byte
		err  error
	)
	if cursor == "" {
		_, _, body, _, err = c.do(ctx, request{
			method:     http.MethodGet,
			path:       path,
			query:      query,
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
	orders, next, err := parse.ParseTrade(body)
	if err != nil {
		return OrderList{}, c.parseErr(err)
	}
	return OrderList{Orders: cardsFrom(orders), Next: next}, nil
}

func cardsFrom(orders []parse.TradeOrder) []OrderCard {
	out := make([]OrderCard, 0, len(orders))
	for _, order := range orders {
		out = append(out, OrderCard{
			ID:       order.ID,
			User:     order.User,
			Status:   order.Status,
			Price:    Money{Minor: order.Price.Minor, Currency: order.Price.Currency},
			HasPrice: order.HasPrice,
		})
	}
	return out
}
