package funpay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestWithdrawArgument(t *testing.T) {
	t.Parallel()
	c, err := New(Options{GoldenKey: "k", UserAgent: "ua"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Withdraw(context.Background(), WithdrawRequest{Receive: Money{Minor: 100, Currency: "RUB"}, Wallet: "nope", Address: "addr"}); err == nil || !strings.Contains(err.Error(), "wallet") {
		t.Fatalf("wallet %v", err)
	}
	const page = `<div class="withdraw-box" data-data="{&quot;extCurrencies&quot;:{&quot;fps&quot;:{&quot;wallets&quot;:[]}}}"></div><select name="wallet_extra"></select>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	client := testClient(t, srv, Options{})
	if _, err = client.Withdraw(context.Background(), WithdrawRequest{Receive: Money{Minor: 100, Currency: "RUB"}, Wallet: WalletFPS, Address: "  "}); err == nil || !strings.Contains(err.Error(), "address") {
		t.Fatalf("address %v", err)
	}
	if _, err = client.Withdraw(context.Background(), WithdrawRequest{Receive: Money{Minor: 100, Currency: "RUB"}, Wallet: WalletFPS, Address: "4111"}); err == nil || !strings.Contains(err.Error(), "bank") {
		t.Fatalf("bank %v", err)
	}
}

func TestWithdrawPreviewError(t *testing.T) {
	t.Parallel()
	var withdraws int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/withdraw/withdraw" {
			withdraws++
			_, _ = io.WriteString(w, `{"error":true,"msg":"Минимальная сумма — 50 ₽."}`)
			return
		}
		_, _ = io.WriteString(w, `{"amount_int":31,"amount_ext":0}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf", 7)
	_, err := c.Withdraw(context.Background(), WithdrawRequest{
		Receive: Money{Minor: 100, Currency: "RUB"},
		Wallet:  WalletFPS,
		Address: "+70000000000",
		Bank:    "tbank",
	})
	var api *APIError
	if !errors.As(err, &api) || api.Message != "Минимальная сумма — 50 ₽." || withdraws != 1 {
		t.Fatalf("%v withdraws %d", err, withdraws)
	}
}

func TestWithdrawTwoFactor(t *testing.T) {
	t.Parallel()
	var withdraws int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/withdraw/withdraw" {
			withdraws++
			_, _ = io.WriteString(w, `{"error":false,"amount_int":"80","amount_ext":"50","url":false,"twofactor_enabled":true}`)
			return
		}
		_, _ = io.WriteString(w, `{"amount_int":80,"amount_ext":0}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf", 7)
	_, err := c.Withdraw(context.Background(), WithdrawRequest{
		Receive: Money{Minor: 5000, Currency: "RUB"},
		Wallet:  WalletFPS,
		Address: "+70000000000",
		Bank:    "tbank",
	})
	if !errors.Is(err, ErrTwoFactor) || withdraws != 1 {
		t.Fatalf("%v withdraws %d", err, withdraws)
	}
}

func TestWithdrawFPS(t *testing.T) {
	t.Parallel()
	var calcBody string
	var previews []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		form, err := url.ParseQuery(string(raw))
		if err != nil {
			t.Errorf("form %v", err)
		}
		switch r.URL.Path {
		case "/withdraw/calc":
			calcBody = form.Encode()
			if form.Get("amount_int") != "" {
				t.Errorf("calc debit %s", form.Get("amount_int"))
			}
			_, _ = io.WriteString(w, `{"amount_int":80,"amount_ext":0}`)
		case "/withdraw/withdraw":
			previews = append(previews, form.Get("preview"))
			if form.Get("preview") == "1" {
				if form.Get("twofactor_code") != "" {
					t.Errorf("code on preview")
				}
				_, _ = io.WriteString(w, `{"error":false,"amount_int":"80","amount_ext":"50","url":false,"twofactor_enabled":false}`)
				return
			}
			if form.Get("twofactor_code") != "123456" || form.Get("amount_ext") != "50" {
				t.Errorf("final code %s receive %s", form.Get("twofactor_code"), form.Get("amount_ext"))
			}
			_, _ = io.WriteString(w, `{"error":false,"url":"https://funpay.com/account/balance"}`)
		case "/users/transactions":
			if form.Get("filter") != TransactionWithdraw || form.Get("continue") != "" || form.Get("user_id") != "7" {
				t.Errorf("list %s", form.Encode())
			}
			_, _ = io.WriteString(w, `<div class="tc-item transaction-status-waiting" data-transaction="542023839"><span class="tc-title">Вывод</span><div class="tc-status">В процессе...</div><div class="tc-price">− 80.00 <span class="unit">₽</span></div></div>`)
			return
		default:
			t.Errorf("path %s", r.URL.Path)
		}
		if form.Get("wallet_extra") != "tbank" || form.Get("ext_currency_id") != WalletFPS {
			t.Errorf("wallet %s %s", form.Get("ext_currency_id"), form.Get("wallet_extra"))
		}
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf", 7)
	got, err := c.Withdraw(context.Background(), WithdrawRequest{
		Receive: Money{Minor: 5000, Currency: "RUB"},
		Wallet:  WalletFPS,
		Address: "+70000000000",
		Bank:    "tbank",
		Code:    "123456",
	})
	if err != nil || got.ID != "542023839" || got.Amount.Minor != -8000 || !strings.Contains(calcBody, "amount_ext=50.00") || len(previews) != 2 || previews[0] != "1" || previews[1] != "" {
		t.Fatalf("%v %#v calc %s previews %v", err, got, calcBody, previews)
	}
}
