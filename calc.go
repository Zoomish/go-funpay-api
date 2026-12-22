package funpay

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

// CalcMethod — способ оплаты из расчёта цены лота.
// Price и Unit — строки ответа FunPay, без перевода в Money.
type CalcMethod struct {
	Name  string
	Price string
	Unit  string
}

// Calc считает цены покупателя по узлу и цене продавца. Запрос не повторяется.
// nodeID <= 0 или пустая цена — [ErrArgument]. Отказ площадки — [APIError]. Нет methods — [ErrParse].
func (c *Client) Calc(ctx context.Context, nodeID int64, price string) ([]CalcMethod, error) {
	price = strings.TrimSpace(price)
	if nodeID <= 0 {
		return nil, fmt.Errorf("%w: node id", ErrArgument)
	}
	if price == "" {
		return nil, fmt.Errorf("%w: price", ErrArgument)
	}
	form := url.Values{}
	form.Set("nodeId", strconv.FormatInt(nodeID, 10))
	form.Set("price", price)
	status, body, err := c.postForm(ctx, "/lots/calc", form)
	if err != nil {
		return nil, err
	}
	if err = jsonAPIResult(status, body, c.goldenKey); err != nil {
		return nil, err
	}
	rows, err := parse.ParseCalc(body)
	if err != nil {
		return nil, c.parseErr(err)
	}
	out := make([]CalcMethod, 0, len(rows))
	for _, row := range rows {
		out = append(out, CalcMethod{Name: row.Name, Price: row.Price, Unit: row.Unit})
	}
	return out, nil
}
