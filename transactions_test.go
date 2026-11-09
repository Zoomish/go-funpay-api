package funpay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestTransactions(t *testing.T) {
	t.Parallel()
	const first = `<div class="dyn-table transactions"><div class="tc-item transaction-status-complete" data-transaction="9"><span class="tc-title">Заказ</span><div class="tc-status">Завершено</div><div class="tc-price">+ 10 <span class="unit">₽</span></div></div></div><input name="continue" value="NEXT">`
	const more = `<div class="tc-item transaction-status-cancel" data-transaction="8"><span class="tc-title">Вывод</span><div class="tc-status">Отменено</div><div class="tc-price">− 5 <span class="unit">₽</span></div></div><input name="continue" value="">`
	var method, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		if r.URL.Path == "/users/transactions" {
			_, _ = io.WriteString(w, more)
			return
		}
		_, _ = io.WriteString(w, first)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf", 42)
	if _, _, err := c.Transactions(context.Background(), "nope", ""); !errors.Is(err, ErrArgument) {
		t.Fatalf("filter %v", err)
	}
	got, next, err := c.Transactions(context.Background(), "", "")
	if err != nil || method != http.MethodGet || next != "NEXT" || len(got) != 1 || got[0].Status != TransactionComplete || got[0].Amount.Minor != 1000 {
		t.Fatalf("%v %s %s %#v", err, method, next, got)
	}
	got, next, err = c.Transactions(context.Background(), TransactionWithdraw, "")
	form, formErr := url.ParseQuery(body)
	if err != nil || formErr != nil || method != http.MethodPost || form.Get("continue") != "" || form.Get("filter") != TransactionWithdraw {
		t.Fatalf("filter page %v %s", err, body)
	}
	got, next, err = c.Transactions(context.Background(), TransactionWithdraw, "NEXT")
	form, formErr = url.ParseQuery(body)
	if err != nil || formErr != nil || method != http.MethodPost || form.Get("user_id") != "42" || form.Get("continue") != "NEXT" || form.Get("filter") != TransactionWithdraw || next != "" || len(got) != 1 || got[0].Status != TransactionCancel || got[0].Amount.Minor != -500 {
		t.Fatalf("%v %s %s %#v", err, method, body, got)
	}
}

func TestTransaction(t *testing.T) {
	t.Parallel()
	var path, query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		query = r.URL.RawQuery
		_, _ = io.WriteString(w, `{"status":"waiting","status_text":"В процессе..."}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	if _, err := c.Transaction(context.Background(), " "); !errors.Is(err, ErrArgument) {
		t.Fatalf("id %v", err)
	}
	got, err := c.Transaction(context.Background(), "542023839")
	if err != nil || path != "/users/transaction" || query != "id=542023839" || got.Status != TransactionWaiting || got.StatusText != "В процессе..." {
		t.Fatalf("%v %s %s %#v", err, path, query, got)
	}
}

func TestWalletsAndWithdrawSaved(t *testing.T) {
	t.Parallel()
	const page = `<div class="withdraw-box" data-data="{&quot;extCurrencies&quot;:{&quot;fps&quot;:{&quot;wallets&quot;:[&quot;+70000000000&quot;]}}}"></div><select name="wallet_extra"><option value="100000000004" class="default" data-content="&lt;span&gt;Т-Банк&lt;/span&gt;"></option></select>`
	var wallet, extra string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/account/balance":
			_, _ = io.WriteString(w, page)
		case "/withdraw/calc":
			raw, _ := io.ReadAll(r.Body)
			form, _ := url.ParseQuery(string(raw))
			wallet = form.Get("wallet")
			extra = form.Get("wallet_extra")
			_, _ = io.WriteString(w, `{"amount_int":80,"amount_ext":0}`)
		default:
			_, _ = io.WriteString(w, `{"error":true,"msg":"стоп"}`)
		}
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf", 7)
	saved, err := c.Wallets(context.Background())
	if err != nil || len(saved) != 1 || saved[0].BankName != "Т-Банк" || saved[0].Addresses[0] != "+70000000000" {
		t.Fatalf("%v %#v", err, saved)
	}
	_, err = c.Withdraw(context.Background(), WithdrawRequest{Receive: Money{Minor: 5000, Currency: "RUB"}, Wallet: WalletFPS})
	var api *APIError
	if !errors.As(err, &api) || wallet != "+70000000000" || extra != "100000000004" {
		t.Fatalf("%v wallet %s bank %s", err, wallet, extra)
	}
}
