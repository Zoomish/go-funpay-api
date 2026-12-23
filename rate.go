package funpay

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

// CurrencyRate — курс кабинета к другой валюте.
// To — валюта, в которую просили курс. From — текущая валюта кабинета.
// Rate — число курса строкой, без округления до сотых.
type CurrencyRate struct {
	From string
	To   string
	Rate string
}

// CurrencyRate читает курс из POST /lots/calc и не меняет валюту аккаунта.
// to — rub, usd или eur; иное значение — [ErrArgument]. Нет сессии — [ErrSession].
// Кабинет уже в этой валюте или в calc нет пары карт — [ErrParse]. Запрос не повторяется.
func (c *Client) CurrencyRate(ctx context.Context, to string) (CurrencyRate, error) {
	want, err := currencyCode(to)
	if err != nil {
		return CurrencyRate{}, err
	}
	if _, err = c.csrfToken(); err != nil {
		return CurrencyRate{}, err
	}
	_, _, body, _, err := c.do(ctx, request{
		method:     http.MethodGet,
		path:       "/",
		idempotent: true,
	})
	if err != nil {
		return CurrencyRate{}, err
	}
	from, err := parse.ParseCabinetCurrency(body)
	if err != nil {
		return CurrencyRate{}, c.parseErr(err)
	}
	if from == want {
		return CurrencyRate{}, fmt.Errorf("%w: currency", ErrParse)
	}
	_, nodes, err := parse.ParseGames(body)
	if err != nil {
		return CurrencyRate{}, c.parseErr(err)
	}
	nodeID := firstLotsNode(nodes)
	if nodeID <= 0 {
		return CurrencyRate{}, fmt.Errorf("%w: node", ErrParse)
	}
	methods, err := c.Calc(ctx, nodeID, "100.00")
	if err != nil {
		return CurrencyRate{}, err
	}
	rows := make([]parse.CalcMethod, 0, len(methods))
	for _, method := range methods {
		rows = append(rows, parse.CalcMethod{Name: method.Name, Price: method.Price, Unit: method.Unit})
	}
	rate, err := parse.RateFromCalc(rows, from, want)
	if err != nil {
		return CurrencyRate{}, c.parseErr(err)
	}
	return CurrencyRate{From: from, To: want, Rate: rate}, nil
}

// SwitchCurrency меняет валюту аккаунта и пересчитывает цены предложений.
// Уходит confirmed=true. to — rub, usd или eur; иное значение — [ErrArgument]. Нет сессии — [ErrSession].
// Отказ площадки — [APIError]. Запрос не повторяется. Адрес из ответа не открывается.
func (c *Client) SwitchCurrency(ctx context.Context, to string) error {
	cy, err := currencyCode(to)
	if err != nil {
		return err
	}
	csrf, err := c.csrfToken()
	if err != nil {
		return err
	}
	form := url.Values{}
	form.Set("cy", strings.ToLower(cy))
	form.Set("csrf_token", csrf)
	form.Set("confirmed", "true")
	status, body, err := c.postForm(ctx, "/account/switchCurrency", form)
	if err != nil {
		return err
	}
	return jsonAPIResult(status, body, c.goldenKey)
}

func currencyCode(to string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(to)) {
	case "rub":
		return "RUB", nil
	case "usd":
		return "USD", nil
	case "eur":
		return "EUR", nil
	default:
		return "", fmt.Errorf("%w: currency", ErrArgument)
	}
}

func firstLotsNode(nodes []parse.Node) int64 {
	for _, node := range nodes {
		if !node.Chips && node.ID > 0 {
			return node.ID
		}
	}
	return 0
}
