package funpay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestOrder(t *testing.T) {
	t.Parallel()
	const page = `{"status":"SUCCESS","data":{"VTWMEWKK":{"order_uid":"VTWMEWKK","game":{"game_id":141},"section":{"local_id":927},"buyer":{"user_id":5,"name":"buyer"},"seller":{"user_id":9,"name":"seller"},"currency":"RUB","amount":"10000.00","status":"refunded","chat":{"node_name":"users-5-9"},"review":{"text":null,"rating":null,"reply":null,"hidden":true},"type_data":{"amount":"1","fields":{"summary":{"value":{"ru":"dragon"}}}}}}}`
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	got, err := c.Order(context.Background(), "#VTWMEWKK")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/api/orders/get" || got.ID != "VTWMEWKK" || got.Status != OrderRefunded || got.Amount.Minor != 1000000 || got.BuyerName != "buyer" || got.NodeName != "users-5-9" || got.Description != "dragon" || got.Review != nil || got.Quantity != 1 {
		t.Fatalf("path %s %#v", path, got)
	}
}

func TestReviewArgument(t *testing.T) {
	t.Parallel()
	c, err := New(Options{GoldenKey: "k", UserAgent: "ua"})
	if err != nil {
		t.Fatal(err)
	}
	if err = c.Review(context.Background(), "", "text", 5); !errors.Is(err, ErrArgument) {
		t.Fatalf("id %v", err)
	}
	if err = c.Review(context.Background(), "A", "  ", 5); !errors.Is(err, ErrArgument) {
		t.Fatalf("text %v", err)
	}
	if err = c.Review(context.Background(), "A", "text", 0); !errors.Is(err, ErrArgument) {
		t.Fatalf("rating %v", err)
	}
}

func TestSalesCursor(t *testing.T) {
	t.Parallel()
	const page = `<div class="dyn-table"><a class="tc-item" href="/orders/ABCD/"><div class="tc-user">buyer</div><div class="tc-status">paid</div><div class="tc-price">10 000.00 ₽</div></a></div><input type="hidden" name="continue" value="NEXT">`
	var method, cont string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		body, _ := io.ReadAll(r.Body)
		cont = string(body)
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	first, err := c.Sales(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodGet || first.Next != "NEXT" || len(first.Orders) != 1 || first.Orders[0].ID != "ABCD" || first.Orders[0].Price.Minor != 1000000 {
		t.Fatalf("first %s %#v", method, first)
	}
	if _, err = c.Sales(context.Background(), "NEXT"); err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPost || cont != "continue=NEXT" {
		t.Fatalf("next %s %s", method, cont)
	}
}

func TestChat(t *testing.T) {
	t.Parallel()
	const page = `<div class="chat-message-list"><div class="chat-msg-item chat-msg-with-head" id="message-5"><div class="media-user-name"><a class="chat-msg-author-link">bob</a><div class="chat-msg-date">18:48</div></div><div class="chat-msg-text">hi</div></div><div class="chat-msg-item" id="message-6"><div class="chat-msg-text"><a class="chat-img-link" href="/a.jpg">pic</a></div></div></div>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/chat/history" {
			_, _ = io.WriteString(w, `{"chat":{"messages":[{"html":"<div class=\"chat-msg-item\" id=\"message-2\"><div class=\"chat-msg-text\">old</div></div>"}],"hasHistory":false}}`)
			return
		}
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	got, err := c.Chat(context.Background(), 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Messages) != 2 || got.Messages[0].Author != "bob" || got.Messages[0].Text != "hi" || got.Messages[0].Time != "18:48" || !got.Messages[1].Image || got.Before != 5 {
		t.Fatalf("%#v", got)
	}
	older, err := c.Chat(context.Background(), 10, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(older.Messages) != 1 || older.Messages[0].Text != "old" || older.Before != 0 {
		t.Fatalf("%#v", older)
	}
}

func TestDeleteOffer(t *testing.T) {
	t.Parallel()
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		_, _ = io.WriteString(w, `{"error":false}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf", 7)
	offer := Offer{Fields: map[string]string{"offer_id": "15", "price": "1"}}
	if err := c.DeleteOffer(context.Background(), offer); err != nil {
		t.Fatal(err)
	}
	if offer.Fields["deleted"] != "" || !strings.Contains(body, "deleted=1") || !strings.Contains(body, "offer_id=15") {
		t.Fatalf("body %s fields %#v", body, offer.Fields)
	}
}

func TestReviewAndImageStatus(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		body string
		api  bool
	}{
		{name: "json", body: `{"error":"нет"}`, api: true},
		{name: "html", body: `<html>`, api: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, tt.body)
			}))
			t.Cleanup(srv.Close)
			c := testClient(t, srv, Options{})
			c.setSession("csrf", 7)
			err := c.Review(context.Background(), "AB", "text", 5)
			if tt.api {
				var api *APIError
				if !errors.As(err, &api) || api.Message != "нет" {
					t.Fatalf("review %v", err)
				}
			} else {
				var status *StatusError
				if !errors.As(err, &status) {
					t.Fatalf("review %v", err)
				}
			}
			if _, err = c.SendImage(context.Background(), 10, []byte("png"), nil); tt.api {
				var api *APIError
				if !errors.As(err, &api) || api.Message != "нет" {
					t.Fatalf("image %v", err)
				}
			} else {
				var status *StatusError
				if !errors.As(err, &status) {
					t.Fatalf("image %v", err)
				}
			}
			if hits.Load() != 2 {
				t.Fatalf("hits %d", hits.Load())
			}
		})
	}
}

func TestBuyAndWithdrawArgument(t *testing.T) {
	t.Parallel()
	c, err := New(Options{GoldenKey: "k", UserAgent: "ua"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Buy(context.Background(), 0, 1, "card", ""); !errors.Is(err, ErrArgument) {
		t.Fatalf("buy %v", err)
	}
	if err = c.Withdraw(context.Background(), Money{Minor: 100, Currency: "RUB"}, "nope", "addr"); err == nil || !strings.Contains(err.Error(), "wallet") {
		t.Fatalf("wallet %v", err)
	}
	if err = c.Withdraw(context.Background(), Money{Minor: 100, Currency: "RUB"}, WalletFPS, "  "); err == nil || !strings.Contains(err.Error(), "address") {
		t.Fatalf("address %v", err)
	}
}

func TestCabinetWrites(t *testing.T) {
	t.Parallel()
	var path, body, buyBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		switch {
		case r.URL.Path == "/lots/offerEdit":
			_, _ = io.WriteString(w, `<form class="form-offer-editor"><div class="form-group has-feedback"><input name="price" value="1"><span class="form-control-feedback">₽</span></div><input name="node_id" value="927"></form>`)
		case r.URL.Path == "/chips/6/trade":
			_, _ = io.WriteString(w, `<form action="/chips/saveOffers"><input name="game" value="141"></form>`)
		case r.URL.Path == "/lots/offer":
			_, _ = io.WriteString(w, `<form action="/orders/new"><input name="csrf_token" value="t"><input name="preview" value="1"><input name="offer_id" value="15"><input name="amount" value="1"><input name="method" value="7"></form>`)
		case r.URL.Path == "/orders/new" && r.Header.Get("X-Requested-With") == "":
			buyBody = body
			_, _ = io.WriteString(w, `<form class="js-form-payment" action=""><input name="csrf_token" value="t"><input name="gate" value="22"><input name="offer_id" value="15"><input name="method" value="card"><input name="amount" value="1"><input name="player" value=""></form>`)
		case r.URL.Path == "/orders/":
			_, _ = io.WriteString(w, `<div class="dyn-table"></div>`)
		default:
			_, _ = io.WriteString(w, `{"error":false,"form":"<form method=\"get\" action=\"/orders/AB/\"></form>"}`)
		}
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf", 7)
	offer, err := c.NewOffer(context.Background(), 927)
	if err != nil || offer.Fields["node_id"] != "927" {
		t.Fatalf("new %v %#v", err, offer)
	}
	chips, err := c.Chips(context.Background(), 6)
	if err != nil || chips.Fields["game"] != "141" {
		t.Fatalf("chips %v %#v", err, chips)
	}
	if err = c.SaveChips(context.Background(), chips); err != nil || path != "/chips/saveOffers" || !strings.Contains(body, "game=141") {
		t.Fatalf("save chips %v %s %s", err, path, body)
	}
	orderID, err := c.Buy(context.Background(), 15, 1, "card", "nick")
	if err != nil || orderID != "AB" || path != "/orders/new" || !strings.Contains(buyBody, "offer_id=15") || !strings.Contains(buyBody, "method=card") || !strings.Contains(body, "gate=22") || !strings.Contains(body, "player=nick") {
		t.Fatalf("buy %v %s %s", err, path, body)
	}
	if err = c.Withdraw(context.Background(), Money{Minor: 150, Currency: "RUB"}, WalletFPS, "4111"); err != nil || path != "/withdraw/withdraw" || !strings.Contains(body, "amount_int=1.50") || !strings.Contains(body, "ext_currency_id="+WalletFPS) {
		t.Fatalf("withdraw %v %s %s", err, path, body)
	}
	if err = c.Review(context.Background(), "#AB", "thanks", 5); err != nil || path != "/orders/review" || !strings.Contains(body, "orderId=AB") {
		t.Fatalf("review %v %s %s", err, path, body)
	}
	list, err := c.Purchases(context.Background(), "")
	if err != nil || path != "/orders/" || len(list.Orders) != 0 {
		t.Fatalf("purchases %v %s %#v", err, path, list)
	}
	if err = c.Touch(context.Background()); err != nil || path != "/" {
		t.Fatalf("touch %v %s", err, path)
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
	const payForm = `<form class="js-form-payment"><input name="csrf_token" value="t"><input name="gate" value="22"><input name="offer_id" value="1"><input name="amount" value="1"></form>`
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

func TestPurchaseUser(t *testing.T) {
	t.Parallel()
	const page = `<div class="dyn-table"><a class="tc-item" href="/orders/AB/"><div class="tc-user"><div class="media-user-name">Seller</div><div class="media-user-status">онлайн</div></div><div class="tc-status">Оплачен</div><div class="tc-price">10 ₽</div></a></div>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	list, err := c.Purchases(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Orders) != 1 || list.Orders[0].User != "Seller" || list.Orders[0].Status != "Оплачен" {
		t.Fatalf("%#v", list.Orders)
	}
}

func TestOrderProtocol(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"status":"FAIL"}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	_, err := c.Order(context.Background(), "AB")
	var api *APIError
	if !errors.As(err, &api) || api.Message != "FAIL" {
		t.Fatalf("%v", err)
	}
}

func TestNewOfferEmptyPrice(t *testing.T) {
	t.Parallel()
	const page = `<form class="form-offer-editor"><div class="form-group has-feedback"><input name="price" value=""><span class="form-control-feedback">₽</span></div><div class="form-group has-feedback"><input name="amount" value=""><span class="form-control-feedback">шт.</span></div><input name="node_id" value="927"><input type="checkbox" name="active" checked></form>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("node") != "927" {
			t.Errorf("node %s", r.URL.RawQuery)
		}
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf", 7)
	offer, err := c.NewOffer(context.Background(), 927)
	if err != nil {
		t.Fatal(err)
	}
	if offer.ID != 0 || offer.Price.Minor != 0 || offer.Price.Currency != "RUB" || offer.Amount != 0 || !offer.Active || offer.Fields["price"] != "" || offer.Fields["node_id"] != "927" {
		t.Fatalf("%#v", offer)
	}
}
