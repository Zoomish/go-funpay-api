package funpay

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

const (
	// WalletQIWI — канал QIWI для [WithdrawRequest.Wallet].
	WalletQIWI = "qiwi"
	// WalletFPS — канал СБП для [WithdrawRequest.Wallet].
	WalletFPS = "fps"
	// WalletUSDTTRC — канал USDT TRC20 для [WithdrawRequest.Wallet].
	WalletUSDTTRC = "usdt_trc"
	// WalletCardRUB — канал карты в рублях для [WithdrawRequest.Wallet].
	WalletCardRUB = "card_rub"
	// WalletCardUSD — канал карты в долларах для [WithdrawRequest.Wallet].
	WalletCardUSD = "card_usd"
	// WalletCardEUR — канал карты в евро для [WithdrawRequest.Wallet].
	WalletCardEUR = "card_eur"
	// WalletWebMoney — канал WebMoney WMZ для [WithdrawRequest.Wallet].
	WalletWebMoney = "wmz"
	// WalletWMR — канал WebMoney WMR для [WithdrawRequest.Wallet].
	WalletWMR = "wmr"
	// WalletWMP — канал WebMoney WMP для [WithdrawRequest.Wallet].
	WalletWMP = "wmp"
	// WalletWME — канал WebMoney WME для [WithdrawRequest.Wallet].
	WalletWME = "wme"
	// WalletYooMoney — канал ЮMoney для [WithdrawRequest.Wallet].
	WalletYooMoney = "yandex"
	// WalletBinanceUSDT — канал Binance USDT для [WithdrawRequest.Wallet].
	WalletBinanceUSDT = "binance_usdt"
	// WalletBinanceUSDC — канал Binance USDC для [WithdrawRequest.Wallet].
	WalletBinanceUSDC = "binance_usdc"
)

// WithdrawRequest — поля вывода, которые заполняет вызывающий.
type WithdrawRequest struct {
	// Receive — сумма к получению.
	Receive Money
	// Wallet — канал вывода.
	Wallet string
	// Address — реквизит. Пустое значение может взять сохранённый адрес канала.
	Address string
	// Bank — банк для [WalletFPS]. Пустое значение может взять сохранённый банк.
	Bank string
	// Code — код 2FA, если он уже есть.
	Code string
}

// Withdraw выводит деньги и возвращает созданную заявку. Запросы вывода не повторяются.
// Неизвестный канал, неположительная сумма или валюта не RUB, USD и EUR — [ErrArgument] до сети.
// Пустой Address берётся из сохранённого адреса канала, пустой Bank у [WalletFPS] — из сохранённого банка; если после этого поле пустое — тоже [ErrArgument].
// Отказ площадки — [APIError], заявка не создаётся. Код нужен, а Code пуст — [ErrTwoFactor], заявка не создаётся. Нет сессии — [ErrSession].
// После второго POST заявка уже создана. Пустой список, другая сумма или страница без заявки — [ErrParse]. Повторный Withdraw отправит деньги ещё раз.
func (c *Client) Withdraw(ctx context.Context, req WithdrawRequest) (Transaction, error) {
	req.Address = strings.TrimSpace(req.Address)
	req.Wallet = strings.TrimSpace(req.Wallet)
	req.Bank = strings.TrimSpace(req.Bank)
	req.Code = strings.TrimSpace(req.Code)
	if req.Receive.Minor <= 0 {
		return Transaction{}, fmt.Errorf("%w: amount", ErrArgument)
	}
	if !knownWallet(req.Wallet) {
		return Transaction{}, fmt.Errorf("%w: wallet", ErrArgument)
	}
	currency := strings.ToLower(strings.TrimSpace(req.Receive.Currency))
	switch currency {
	case "rub", "usd", "eur":
	default:
		return Transaction{}, fmt.Errorf("%w: currency", ErrArgument)
	}
	if req.Address == "" || (req.Wallet == WalletFPS && req.Bank == "") {
		saved, err := c.savedWallet(ctx, req.Wallet)
		if err != nil {
			return Transaction{}, err
		}
		if req.Address == "" && len(saved.Addresses) > 0 {
			req.Address = saved.Addresses[0]
		}
		if req.Bank == "" {
			req.Bank = saved.Bank
		}
	}
	if req.Address == "" {
		return Transaction{}, fmt.Errorf("%w: address", ErrArgument)
	}
	if req.Wallet == WalletFPS && req.Bank == "" {
		return Transaction{}, fmt.Errorf("%w: bank", ErrArgument)
	}
	csrf, err := c.csrfToken()
	if err != nil {
		return Transaction{}, err
	}
	base := url.Values{}
	base.Set("csrf_token", csrf)
	base.Set("currency_id", currency)
	base.Set("ext_currency_id", req.Wallet)
	base.Set("wallet", req.Address)
	if req.Bank != "" {
		base.Set("wallet_extra", req.Bank)
	}
	calc := cloneValues(base)
	calc.Set("amount_ext", major(req.Receive.Minor))
	status, body, err := c.postForm(ctx, "/withdraw/calc", calc)
	if err != nil {
		return Transaction{}, err
	}
	if err = jsonAPIResult(status, body, c.goldenKey); err != nil {
		return Transaction{}, err
	}
	debit, quoted, err := withdrawDebit(body)
	if err != nil {
		return Transaction{}, err
	}
	receive := major(req.Receive.Minor)
	if !amountZero(quoted) {
		receive = quoted
	}
	preview := cloneValues(base)
	preview.Set("amount_int", debit)
	preview.Set("amount_ext", receive)
	preview.Set("preview", "1")
	status, body, err = c.postForm(ctx, "/withdraw/withdraw", preview)
	if err != nil {
		return Transaction{}, err
	}
	if err = jsonAPIResult(status, body, c.goldenKey); err != nil {
		return Transaction{}, err
	}
	confirmed, err := withdrawConfirm(body)
	if err != nil {
		return Transaction{}, err
	}
	if confirmed.TwoFactor && req.Code == "" {
		return Transaction{}, ErrTwoFactor
	}
	if confirmed.Debit != "" {
		debit = confirmed.Debit
	}
	if confirmed.Receive != "" {
		receive = confirmed.Receive
	}
	final := cloneValues(base)
	final.Set("amount_int", debit)
	final.Set("amount_ext", receive)
	final.Set("preview", "")
	if req.Code != "" {
		final.Set("twofactor_code", req.Code)
	}
	status, body, err = c.postForm(ctx, "/withdraw/withdraw", final)
	if err != nil {
		return Transaction{}, err
	}
	if err = jsonAPIResult(status, body, c.goldenKey); err != nil {
		return Transaction{}, err
	}
	rows, _, err := c.Transactions(ctx, TransactionWithdraw, "")
	if err != nil {
		return Transaction{}, err
	}
	if len(rows) == 0 || !rows[0].HasAmount || !sameDebit(rows[0].Amount.Minor, debit) {
		return Transaction{}, fmt.Errorf("%w: withdraw", ErrParse)
	}
	return rows[0], nil
}

func sameDebit(minor int64, debit string) bool {
	if minor < 0 {
		minor = -minor
	}
	order, err := cmpDecimal(major(minor), debit)
	return err == nil && order == 0
}

func (c *Client) savedWallet(ctx context.Context, code string) (SavedWallet, error) {
	rows, err := c.Wallets(ctx)
	if err != nil {
		return SavedWallet{}, err
	}
	for _, row := range rows {
		if row.Code == code {
			return row, nil
		}
	}
	return SavedWallet{}, nil
}

func knownWallet(wallet string) bool {
	switch wallet {
	case WalletQIWI, WalletFPS, WalletUSDTTRC, WalletCardRUB, WalletCardUSD, WalletCardEUR, WalletWebMoney, WalletWMR, WalletWMP, WalletWME, WalletYooMoney, WalletBinanceUSDT, WalletBinanceUSDC:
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

func cloneValues(src url.Values) url.Values {
	dst := make(url.Values, len(src))
	for key, values := range src {
		dst[key] = append([]string(nil), values...)
	}
	return dst
}

func withdrawDebit(body []byte) (string, string, error) {
	var doc struct {
		AmountInt json.RawMessage `json:"amount_int"`
		AmountExt json.RawMessage `json:"amount_ext"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(body), &doc); err != nil {
		return "", "", fmt.Errorf("%w: withdraw", ErrParse)
	}
	debit, debitOK := amountText(doc.AmountInt)
	receive, receiveOK := amountText(doc.AmountExt)
	if !debitOK || amountZero(debit) {
		return "", "", fmt.Errorf("%w: withdraw", ErrParse)
	}
	if !receiveOK || amountZero(receive) {
		receive = ""
	}
	return debit, receive, nil
}

type withdrawPreview struct {
	Debit     string
	Receive   string
	TwoFactor bool
}

func withdrawConfirm(body []byte) (withdrawPreview, error) {
	var doc struct {
		AmountInt        json.RawMessage `json:"amount_int"`
		AmountExt        json.RawMessage `json:"amount_ext"`
		TwofactorEnabled bool            `json:"twofactor_enabled"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(body), &doc); err != nil {
		return withdrawPreview{}, fmt.Errorf("%w: withdraw", ErrParse)
	}
	debit, _ := amountText(doc.AmountInt)
	receive, _ := amountText(doc.AmountExt)
	if amountZero(debit) {
		debit = ""
	}
	if amountZero(receive) {
		receive = ""
	}
	return withdrawPreview{Debit: debit, Receive: receive, TwoFactor: doc.TwofactorEnabled}, nil
}

func amountText(raw json.RawMessage) (string, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return "", false
	}
	if raw[0] == '"' {
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return "", false
		}
		text = strings.TrimSpace(text)
		if _, err := cmpDecimal(text, "0"); err != nil {
			return "", false
		}
		return text, true
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var number json.Number
	if err := dec.Decode(&number); err != nil {
		return "", false
	}
	text := number.String()
	if _, err := cmpDecimal(text, "0"); err != nil {
		return "", false
	}
	return text, true
}

func amountZero(value string) bool {
	if strings.TrimSpace(value) == "" {
		return true
	}
	order, err := cmpDecimal(value, "0")
	return err != nil || order == 0
}
