package funpay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBuyArgument(t *testing.T) {
	t.Parallel()
	c, err := New(Options{GoldenKey: "k", UserAgent: "ua"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Buy(context.Background(), 0, 1, "card", ""); !errors.Is(err, ErrArgument) {
		t.Fatalf("buy %v", err)
	}
}

func TestBuyPostsPaymentForm(t *testing.T) {
	t.Parallel()
	var path, body, buyBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		switch {
		case r.URL.Path == "/lots/offer":
			_, _ = io.WriteString(w, `<form action="/orders/new"><input name="csrf_token" value="t"><input name="preview" value="1"><input name="offer_id" value="15"><input name="amount" value="1"><input name="method" value="7"></form>`)
		case r.URL.Path == "/orders/new" && r.Header.Get("X-Requested-With") == "":
			buyBody = body
			_, _ = io.WriteString(w, `<span class="js-balance-total">10</span><span class="js-balance-unit">₽</span><span class="js-payment-sum">0</span><span class="js-payment-unit">₽</span><form class="js-form-payment" action=""><input name="csrf_token" value="t"><input name="gate" value="22"><input name="offer_id" value="15"><input name="method" value="card"><input name="amount" value="1"><input name="player" value=""></form>`)
		default:
			_, _ = io.WriteString(w, `{"error":false,"form":"<form method=\"get\" action=\"/orders/AB/\"></form>"}`)
		}
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf", 7)
	orderID, err := c.Buy(context.Background(), 15, 1, "card", "nick")
	if err != nil || orderID != "AB" || path != "/orders/new" || !strings.Contains(buyBody, "offer_id=15") || !strings.Contains(buyBody, "method=card") || !strings.Contains(body, "gate=22") || !strings.Contains(body, "player=nick") {
		t.Fatalf("buy %v %s %s", err, path, body)
	}
}

func TestBuyResult(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		body    string
		wantErr error
		api     string
	}{
		{name: "empty", body: "", wantErr: ErrParse},
		{name: "html", body: "<html></html>", wantErr: ErrParse},
		{name: "preview", body: `{"error":false,"form":false}`, wantErr: ErrParse},
		{name: "danger", body: `<div class="alert alert-danger">нет денег</div>`, api: "нет денег"},
		{name: "break", body: `<div class="alert alert-danger">нет<br>денег</div>`, api: "нетденег"},
		{name: "json", body: `{"error":"занято"}`, api: "занято"},
		{name: "ok", body: `{"error":false,"form":"<form method=\"get\" action=\"/orders/AB/\"></form>"}`},
	}
	const offerForm = `<form action="/orders/new"><input name="csrf_token" value="t"><input name="preview" value="1"><input name="offer_id" value="1"><input name="amount" value="1"><input name="method" value="7"></form>`
	const payForm = `<span class="js-balance-total">10</span><span class="js-balance-unit">₽</span><span class="js-payment-sum">0</span><span class="js-payment-unit">₽</span><form class="js-form-payment"><input name="csrf_token" value="t"><input name="gate" value="22"><input name="offer_id" value="1"><input name="amount" value="1"></form>`
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/lots/offer":
					_, _ = io.WriteString(w, offerForm)
				case r.Method == http.MethodPost && r.Header.Get("X-Requested-With") == "" && tt.api == "":
					_, _ = io.WriteString(w, payForm)
				case r.Method == http.MethodPost && r.Header.Get("X-Requested-With") == "" && (tt.name == "danger" || tt.name == "break"):
					_, _ = io.WriteString(w, tt.body)
				default:
					_, _ = io.WriteString(w, tt.body)
				}
			}))
			t.Cleanup(srv.Close)
			c := testClient(t, srv, Options{})
			c.setSession("csrf", 1)
			id, err := c.Buy(context.Background(), 1, 1, "card", "")
			if tt.api != "" {
				var api *APIError
				if !errors.As(err, &api) || api.Message != tt.api || id != "" {
					t.Fatalf("%s %v", id, err)
				}
				return
			}
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) || id != "" {
					t.Fatalf("%s %v", id, err)
				}
				return
			}
			if err != nil || id != "AB" {
				t.Fatalf("%s %v", id, err)
			}
		})
	}
}

func TestBuyInsufficientBalance(t *testing.T) {
	t.Parallel()
	var payPosts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/lots/offer":
			_, _ = io.WriteString(w, `<form action="/orders/new"><input name="csrf_token" value="t"><input name="offer_id" value="1"><input name="amount" value="1"></form>`)
		case r.Header.Get("X-Requested-With") == "":
			_, _ = io.WriteString(w, `<span class="js-balance-total">0.50</span><span class="js-balance-unit">₽</span><span class="js-payment-sum">1.22</span><span class="js-payment-unit">₽</span><form class="js-form-payment"><input name="csrf_token" value="t"></form>`)
		default:
			payPosts++
		}
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	_, err := c.Buy(context.Background(), 1, 1, "card", "")
	var short *InsufficientBalanceError
	if !errors.As(err, &short) || !errors.Is(err, ErrInsufficientBalance) || short.Available.Minor != 50 || short.Available.Currency != "RUB" || short.Due.Minor != 122 || short.Due.Currency != "RUB" || payPosts != 0 {
		t.Fatalf("%v posts %d", err, payPosts)
	}
}
