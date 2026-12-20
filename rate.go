package funpay

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

// CurrencyRate — курс, который FunPay показывает перед сменой валюты.
// To — валюта, в которую просили переключиться. From — валюта, за одну единицу которой назван курс.
// Rate — число курса строкой, без округления до сотых.
type CurrencyRate struct {
	From string
	To   string
	Rate string
}

// CurrencyRate читает курс перед сменой валюты и не пересчитывает цены предложений.
// to — rub, usd или eur; иное значение — [ErrArgument]. Нет сессии — [ErrSession].
// В ответе нет курса — [ErrParse]. Запрос не повторяется.
func (c *Client) CurrencyRate(ctx context.Context, to string) (CurrencyRate, error) {
	cy := strings.ToLower(strings.TrimSpace(to))
	switch cy {
	case "rub", "usd", "eur":
	default:
		return CurrencyRate{}, fmt.Errorf("%w: currency", ErrArgument)
	}
	csrf, err := c.csrfToken()
	if err != nil {
		return CurrencyRate{}, err
	}
	form := url.Values{}
	form.Set("cy", cy)
	form.Set("csrf_token", csrf)
	form.Set("confirmed", "false")
	status, body, err := c.postForm(ctx, "/account/switchCurrency", form)
	if err != nil {
		return CurrencyRate{}, err
	}
	if err = jsonAPIResult(status, body, c.goldenKey); err != nil {
		return CurrencyRate{}, err
	}
	got, err := parse.ParseCurrencyRate(body)
	if err != nil {
		return CurrencyRate{}, c.parseErr(err)
	}
	return CurrencyRate{From: got.From, To: got.To, Rate: got.Rate}, nil
}
