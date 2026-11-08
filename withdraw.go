package funpay

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

const (
	// WalletQIWI и соседние — коды ext_currency_id. WalletFPS — СБП.
	WalletQIWI     = "qiwi"
	WalletFPS      = "fps"
	WalletBinance  = "binance"
	WalletUSDTTRC  = "usdt_trc"
	WalletCardRUB  = "card_rub"
	WalletCardUSD  = "card_usd"
	WalletCardEUR  = "card_eur"
	WalletWebMoney = "wmz"
)

// Withdraw отправляет заявку на вывод и не повторяет запрос.
// Неположительная сумма, пустой адрес, неизвестный код или валюта не RUB, USD и EUR — [ErrArgument].
func (c *Client) Withdraw(ctx context.Context, amount Money, wallet, address string) error {
	address = strings.TrimSpace(address)
	wallet = strings.TrimSpace(wallet)
	if amount.Minor <= 0 {
		return fmt.Errorf("%w: amount", ErrArgument)
	}
	if address == "" {
		return fmt.Errorf("%w: address", ErrArgument)
	}
	if !knownWallet(wallet) {
		return fmt.Errorf("%w: wallet", ErrArgument)
	}
	code := strings.ToLower(strings.TrimSpace(amount.Currency))
	switch code {
	case "rub", "usd", "eur":
	default:
		return fmt.Errorf("%w: currency", ErrArgument)
	}
	csrf, err := c.csrfToken()
	if err != nil {
		return err
	}
	form := url.Values{}
	form.Set("csrf_token", csrf)
	form.Set("currency_id", code)
	form.Set("ext_currency_id", wallet)
	form.Set("wallet", address)
	form.Set("amount_int", major(amount.Minor))
	status, body, err := c.postForm(ctx, "/withdraw/withdraw", form)
	if err != nil {
		return err
	}
	return jsonAPIResult(status, body, c.goldenKey)
}

func knownWallet(wallet string) bool {
	switch wallet {
	case WalletQIWI, WalletFPS, WalletBinance, WalletUSDTTRC, WalletCardRUB, WalletCardUSD, WalletCardEUR, WalletWebMoney:
		return true
	default:
		return false
	}
}

func major(minor int64) string {
	sign := ""
	if minor < 0 {
		sign = "-"
		minor = -minor
	}
	return fmt.Sprintf("%s%d.%02d", sign, minor/100, minor%100)
}
