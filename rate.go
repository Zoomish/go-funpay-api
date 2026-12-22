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
// Уходит confirmed=false. to — rub, usd или eur; иное значение — [ErrArgument]. Нет сессии — [ErrSession].
// В ответе нет курса — [ErrParse]. Запрос не повторяется.
func (c *Client) CurrencyRate(ctx context.Context, to string) (CurrencyRate, error) {
	status, body, err := c.switchCurrency(ctx, to, false)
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

// SwitchCurrency меняет валюту аккаунта и пересчитывает цены предложений.
// Уходит confirmed=true. to — rub, usd или eur; иное значение — [ErrArgument]. Нет сессии — [ErrSession].
// Отказ площадки — [APIError]. Запрос не повторяется. Адрес из ответа не открывается.
func (c *Client) SwitchCurrency(ctx context.Context, to string) error {
	status, body, err := c.switchCurrency(ctx, to, true)
	if err != nil {
		return err
	}
	return jsonAPIResult(status, body, c.goldenKey)
}

func (c *Client) switchCurrency(ctx context.Context, to string, confirmed bool) (int, []byte, error) {
	cy := strings.ToLower(strings.TrimSpace(to))
	switch cy {
	case "rub", "usd", "eur":
	default:
		return 0, nil, fmt.Errorf("%w: currency", ErrArgument)
	}
	csrf, err := c.csrfToken()
	if err != nil {
		return 0, nil, err
	}
	form := url.Values{}
	form.Set("cy", cy)
	form.Set("csrf_token", csrf)
	form.Set("confirmed", "false")
	if confirmed {
		form.Set("confirmed", "true")
	}
	return c.postForm(ctx, "/account/switchCurrency", form)
}
