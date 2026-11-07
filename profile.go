package funpay

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

// Profile — продавец с главной страницы.
// Locale взята со страницы. Locale клиента от неё не меняется.
type Profile struct {
	UserID   int64
	Username string
	Locale   Locale
	Balance  Money
}

// CurrencyBalance — полный и доступный остаток одной валюты.
type CurrencyBalance struct {
	Total     Money
	Available Money
}

// Balance — остатки RUB, USD и EUR со страницы оффера.
type Balance struct {
	RUB CurrencyBalance
	USD CurrencyBalance
	EUR CurrencyBalance
}

// Profile читает ник и бейдж баланса с главной.
// Если data-app-data разобран, csrf и userId записываются даже когда ник или бейдж сломаны.
// Сломанный бейдж пару не замораживает: [Client.Refresh] при том же разборе её заменяет.
// Locale в результате взята со страницы и не меняет локаль клиента.
func (c *Client) Profile(ctx context.Context) (Profile, error) {
	_, _, body, _, err := c.do(ctx, request{
		method:     http.MethodGet,
		path:       "/",
		idempotent: true,
	})
	if err != nil {
		return Profile{}, err
	}
	home, err := parse.ParseHome(body)
	if home.App.CSRF != "" && home.App.UserID > 0 {
		c.setSession(home.App.CSRF, home.App.UserID)
	}
	if err != nil {
		return Profile{}, c.parseErr(err)
	}
	return Profile{
		UserID:   home.App.UserID,
		Username: home.Username,
		Locale:   Locale(home.App.Locale),
		Balance:  Money{Minor: home.Badge.Minor, Currency: home.Badge.Currency},
	}, nil
}

// Balance читает data-balance-* со страницы лота offerID.
// Загруженная сессия для этого запроса не нужна.
func (c *Client) Balance(ctx context.Context, offerID int64) (Balance, error) {
	if offerID <= 0 {
		return Balance{}, fmt.Errorf("%w: offer id", ErrArgument)
	}
	query := url.Values{}
	query.Set("id", strconv.FormatInt(offerID, 10))
	_, _, body, _, err := c.do(ctx, request{
		method:     http.MethodGet,
		path:       "/lots/offer",
		query:      query,
		idempotent: true,
	})
	if err != nil {
		return Balance{}, err
	}
	got, err := parse.ParseOfferBalance(body)
	if err != nil {
		return Balance{}, c.parseErr(err)
	}
	return Balance{
		RUB: currencyBalance(got.RUB),
		USD: currencyBalance(got.USD),
		EUR: currencyBalance(got.EUR),
	}, nil
}

func currencyBalance(sum parse.CurrencySum) CurrencyBalance {
	return CurrencyBalance{
		Total:     Money{Minor: sum.Total.Minor, Currency: sum.Total.Currency},
		Available: Money{Minor: sum.Available.Minor, Currency: sum.Available.Currency},
	}
}
