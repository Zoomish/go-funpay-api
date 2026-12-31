package funpay

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

const (
	// OrderUnpaid — значение [Order.Status]: заказ не оплачен.
	OrderUnpaid = "unpaid"
	// OrderPaid — значение [Order.Status]: заказ оплачен.
	OrderPaid = "paid"
	// OrderClosed — значение [Order.Status]: заказ закрыт.
	OrderClosed = "closed"
	// OrderRefunded — значение [Order.Status]: полный возврат.
	OrderRefunded = "refunded"
	// OrderPartiallyRefunded — значение [Order.Status]: частичный возврат.
	OrderPartiallyRefunded = "partially_refunded"
)

// Order — один заказ. Amount — сумма, Quantity — число единиц.
// NodeName — имя узла чата, не id чата и не [Node.ID].
// Fields — значения полей формы заказа. Ключ username не подменяет Player.
// OfferID — номер объявления FunPay. Пустая строка, если площадка его не отдала.
// PaidAt — время оплаты на FunPay. Нулевое, если времени нет.
type Order struct {
	ID          string
	Status      string
	Amount      Money
	Quantity    int64
	BuyerID     int64
	BuyerName   string
	SellerID    int64
	SellerName  string
	NodeName    string
	NodeID      int64
	GameID      int64
	Description string
	Player      string
	Fields      map[string]string
	Secrets     []string
	OfferID     string
	PaidAt      time.Time
	// Review — отзыв этого заказа. nil, если текста, оценки и ответа нет.
	Review *Review
}

// Review — отзыв к заказу.
type Review struct {
	Rating int
	Text   string
	Reply  string
	Hidden bool
}

// Order читает один заказ по id.
// Пустой id — [ErrArgument]. Ведущий # снимается.
// Статус ответа площадки кроме успеха — [APIError]. Заказа нет в теле — [ErrParse].
func (c *Client) Order(ctx context.Context, orderID string) (Order, error) {
	id := strings.TrimPrefix(strings.TrimSpace(orderID), "#")
	if id == "" {
		return Order{}, fmt.Errorf("%w: order id", ErrArgument)
	}
	payload, err := json.Marshal(map[string]any{
		"order_uids": []string{id},
		"include":    []string{"details", "users", "review"},
	})
	if err != nil {
		return Order{}, fmt.Errorf("funpay: order: %w", err)
	}
	header := make(http.Header)
	header.Set("Content-Type", "application/json")
	header.Set("Accept-Language", string(c.locale))
	status, _, body, _, err := c.do(ctx, request{
		method:     http.MethodPost,
		path:       "/api/orders/get",
		header:     header,
		body:       payload,
		idempotent: true,
	})
	if err != nil {
		return Order{}, err
	}
	if err = c.orderProtocol(status, body); err != nil {
		return Order{}, err
	}
	got, err := parse.ParseOrder(body, id)
	if err != nil {
		return Order{}, c.parseErr(err)
	}
	return orderFrom(got), nil
}

func (c *Client) orderProtocol(status int, body []byte) error {
	if err := jsonAPIResult(status, body, c.goldenKey); err != nil {
		return err
	}
	var doc struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(body), &doc); err != nil {
		return c.parseErr(err)
	}
	if doc.Status == "SUCCESS" {
		return nil
	}
	msg := doc.Status
	if msg == "" {
		msg = "status"
	}
	return &APIError{Status: status, Message: redact(c.goldenKey, msg)}
}

func orderFrom(got parse.OrderData) Order {
	out := Order{
		ID:          got.ID,
		Status:      got.Status,
		Amount:      Money{Minor: got.Minor, Currency: got.Currency},
		Quantity:    got.Quantity,
		BuyerID:     got.BuyerID,
		BuyerName:   got.BuyerName,
		SellerID:    got.SellerID,
		SellerName:  got.SellerName,
		NodeName:    got.NodeName,
		NodeID:      got.NodeID,
		GameID:      got.GameID,
		Description: got.Description,
		Player:      got.Player,
		Fields:      got.Fields,
		Secrets:     got.Secrets,
		OfferID:     got.OfferID,
		PaidAt:      got.PaidAt,
	}
	if got.Review != nil {
		out.Review = &Review{
			Rating: got.Review.Rating,
			Text:   got.Review.Text,
			Reply:  got.Review.Reply,
			Hidden: got.Review.Hidden,
		}
	}
	return out
}
