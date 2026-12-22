package funpay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestOffer(t *testing.T) {
	t.Parallel()
	body := readTestdata(t, "testdata/offer_edit.html")
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Path + "?" + r.URL.RawQuery
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{Locale: LocaleEN})
	c.setSession("csrf-test", 42)
	offer, err := c.Offer(context.Background(), 15)
	if err != nil {
		t.Fatal(err)
	}
	if offer.ID != 15 || offer.Amount != 3 || !offer.Active || offer.Title != "Sword" {
		t.Fatalf("%#v", offer)
	}
	if offer.Price.Minor != 150050 || offer.Price.Currency != "RUB" {
		t.Fatalf("price %#v", offer.Price)
	}
	if offer.Fields["csrf_token"] != "old-csrf" || offer.Fields["price"] != "1500.50" || offer.Fields["server"] != "ru" || offer.Fields["active"] != "on" {
		t.Fatalf("fields %#v", offer.Fields)
	}
	if _, ok := offer.Fields["auto"]; ok {
		t.Fatalf("unchecked checkbox %#v", offer.Fields)
	}
	if _, ok := offer.Fields["secret"]; !ok || offer.Fields["secret"] != "x" {
		t.Fatalf("hidden select %#v", offer.Fields)
	}
	server := offer.Choices["server"]
	if len(server) != 2 || server[0] != (FieldChoice{Value: "eu", Label: "EU"}) || server[1] != (FieldChoice{Value: "ru", Label: "RU"}) {
		t.Fatalf("choices %#v", offer.Choices)
	}
	if len(offer.Choices["secret"]) != 1 || offer.Choices["secret"][0] != (FieldChoice{Value: "x", Label: "x"}) {
		t.Fatalf("secret %#v", offer.Choices["secret"])
	}
	if got != "/en/lots/offerEdit?offer=15" {
		t.Fatalf("path %s", got)
	}
}

func TestOfferEmptyAmount(t *testing.T) {
	t.Parallel()
	const page = `<form class="form-offer-editor"><div class="form-group has-feedback"><input name="price" value="10"><span class="form-control-feedback">₽</span></div><div class="form-group has-feedback"><input name="amount" value=""><span class="form-control-feedback">шт.</span></div><input name="offer_id" value="15"><input type="checkbox" name="active" checked></form>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	offer, err := c.Offer(context.Background(), 15)
	if err != nil {
		t.Fatal(err)
	}
	if offer.Amount != 0 || offer.Fields["amount"] != "" || offer.Price.Minor != 1000 {
		t.Fatalf("%#v", offer)
	}
}

func TestOfferEmptyPrice(t *testing.T) {
	t.Parallel()
	const page = `<form class="form-offer-editor"><div class="form-group has-feedback"><input name="price" value=""><span class="form-control-feedback">₽</span></div><input name="amount" value="1"><input name="offer_id" value="15"></form>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	if _, err := c.Offer(context.Background(), 15); !errors.Is(err, ErrParse) {
		t.Fatalf("got %v", err)
	}
}

func TestOfferPriceCurrencySurvivesAmountSuffix(t *testing.T) {
	t.Parallel()
	const page = `<form class="form-offer-editor">` +
		`<div class="form-group"><span class="form-control-feedback">$</span></div>` +
		`<div class="form-group has-feedback"><input name="price" value="10.00"><span class="form-control-feedback">₽</span></div>` +
		`<div class="form-group has-feedback"><input name="amount" value="2"><span class="form-control-feedback">шт.</span></div>` +
		`<input name="fields[summary][ru]" value="Тест">` +
		`<input type="checkbox" name="active" checked>` +
		`</form>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	offer, err := c.Offer(context.Background(), 15)
	if err != nil {
		t.Fatal(err)
	}
	if offer.Title != "Тест" || offer.Amount != 2 || !offer.Active || offer.Price.Minor != 1000 || offer.Price.Currency != "RUB" {
		t.Fatalf("%#v", offer)
	}
}

func TestOfferParseErrors(t *testing.T) {
	t.Parallel()
	pages := []string{
		`<html><body>no form</body></html>`,
		`<form class="form-offer-editor"><input name="amount" value="1"><span class="form-control-feedback">₽</span></form>`,
	}
	for _, page := range pages {
		t.Run(page, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, page)
			}))
			t.Cleanup(srv.Close)
			c := testClient(t, srv, Options{})
			c.setSession("csrf-test", 42)
			if _, err := c.Offer(context.Background(), 15); !errors.Is(err, ErrParse) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestSaveOffer(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("X-Requested-With") != "XMLHttpRequest" {
			t.Errorf("xhr %q", r.Header.Get("X-Requested-With"))
		}
		body, _ := io.ReadAll(r.Body)
		form, err := url.ParseQuery(string(body))
		if err != nil {
			t.Errorf("form %v", err)
		}
		if form.Get("csrf_token") != "csrf-test" || form.Get("price") != "1500.50" {
			t.Errorf("form %v", form)
		}
		_, _ = io.WriteString(w, `{}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	fields := map[string]string{"csrf_token": "old-csrf", "price": "1500.50", "offer_id": "15"}
	err := c.SaveOffer(context.Background(), Offer{Price: Money{Minor: 1, Currency: "RUB"}, Fields: fields})
	if err != nil {
		t.Fatal(err)
	}
	if fields["csrf_token"] != "old-csrf" {
		t.Fatalf("mutated %#v", fields)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits %d", hits.Load())
	}
}

func TestSaveOfferJSON(t *testing.T) {
	t.Parallel()
	pages := []struct {
		body    string
		wantErr bool
		message string
	}{
		{body: `{}`},
		{body: `{"error":false}`},
		{body: `{"errors":{"price":"bad"}}`, wantErr: true, message: "price=bad"},
		{body: `{"error":true,"msg":"нельзя"}`, wantErr: true, message: "нельзя"},
		{body: `{"error":{"code":"E","message":"m"}}`, wantErr: true, message: "m"},
		{body: `not-json`, wantErr: true},
	}
	for _, page := range pages {
		t.Run(page.body, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, page.body)
			}))
			t.Cleanup(srv.Close)
			c := testClient(t, srv, Options{})
			c.setSession("csrf-test", 42)
			err := c.SaveOffer(context.Background(), Offer{Fields: map[string]string{"price": "1"}})
			if page.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				if page.message != "" {
					var api *APIError
					if !errors.As(err, &api) || api.Message != page.message {
						t.Fatalf("got %v", err)
					}
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSaveOfferNoRetry(t *testing.T) {
	t.Parallel()
	var posts atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("POST /lots/offerSave", func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		http.Redirect(w, r, "/account/login", http.StatusFound)
	})
	mux.HandleFunc("GET /account/login", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	err := c.SaveOffer(context.Background(), Offer{Fields: map[string]string{"price": "1"}})
	if !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("got %v", err)
	}
	if posts.Load() != 1 {
		t.Fatalf("posts %d", posts.Load())
	}

	var hits atomic.Int32
	limited := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(limited.Close)
	limitedClient := testClient(t, limited, Options{})
	limitedClient.setSession("csrf-test", 42)
	sl := &recordSleep{}
	limitedClient.sleep = sl
	err = limitedClient.SaveOffer(context.Background(), Offer{Fields: map[string]string{"price": "1"}})
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("got %v", err)
	}
	if hits.Load() != 1 || len(sl.durations()) != 0 {
		t.Fatalf("hits %d sleeps %v", hits.Load(), sl.durations())
	}
}

func TestRaise(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("X-Requested-With") != "XMLHttpRequest" {
			t.Errorf("xhr %q", r.Header.Get("X-Requested-With"))
		}
		body, _ := io.ReadAll(r.Body)
		form, err := url.ParseQuery(string(body))
		if err != nil {
			t.Errorf("form %v", err)
		}
		if form.Get("game_id") != "7" || form.Get("node_id") != "1" || form.Get("csrf_token") != "csrf-test" {
			t.Errorf("form %v", form)
		}
		if len(form["node_ids[]"]) != 2 || form["node_ids[]"][0] != "1" || form["node_ids[]"][1] != "2" {
			t.Errorf("nodes %v", form["node_ids[]"])
		}
		_, _ = io.WriteString(w, `{"wait":120}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	got, err := c.Raise(context.Background(), 7, []int64{1, 2})
	if err != nil {
		t.Fatal(err)
	}
	if got.NextWait != 120*time.Second {
		t.Fatalf("wait %s", got.NextWait)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits %d", hits.Load())
	}
}

func TestRaiseCooldown(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"error":true,"msg":"Подождите 30 секунд"}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	_, err := c.Raise(context.Background(), 7, []int64{1})
	var cool *RaiseCooldownError
	if !errors.As(err, &cool) || !errors.Is(err, ErrRaiseCooldown) || cool.Wait != 0 {
		t.Fatalf("got %v", err)
	}
}

func TestRaiseCooldownUsesWaitField(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"error":true,"msg":"Подождите","wait":30}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	_, err := c.Raise(context.Background(), 7, []int64{1})
	var cool *RaiseCooldownError
	if !errors.As(err, &cool) || cool.Wait != 30*time.Second {
		t.Fatalf("got %v", err)
	}
}

func TestRaiseIncomplete(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = io.WriteString(w, `{"url":"https://funpay.com/lots/raise"}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	_, err := c.Raise(context.Background(), 7, []int64{1})
	if !errors.Is(err, ErrRaiseIncomplete) {
		t.Fatalf("got %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits %d", hits.Load())
	}
}

func TestOfferIDsDoNotConnect(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	hc := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		hits.Add(1)
		return nil, errors.New("called")
	})}
	c, err := New(Options{GoldenKey: "k", UserAgent: "ua", HTTPClient: hc})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Offer(context.Background(), 0); err == nil {
		t.Fatal("offer id")
	}
	if _, err = c.Raise(context.Background(), 0, []int64{1}); err == nil {
		t.Fatal("game id")
	}
	if _, err = c.Raise(context.Background(), 7, nil); err == nil {
		t.Fatal("nodes")
	}
	if hits.Load() != 0 {
		t.Fatalf("hits %d", hits.Load())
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

func TestNewOfferNode(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `<form class="form-offer-editor"><div class="form-group has-feedback"><input name="price" value="1"><span class="form-control-feedback">₽</span></div><input name="node_id" value="927"></form>`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf", 7)
	offer, err := c.NewOffer(context.Background(), 927)
	if err != nil || offer.Fields["node_id"] != "927" {
		t.Fatalf("new %v %#v", err, offer)
	}
}

func TestBuyerPricesNotSaved(t *testing.T) {
	t.Parallel()
	const page = `<form class="form-offer-editor"><div class="form-group"><input name="offer_id" value="5"><input name="price" value="10"><span class="form-control-feedback">₽</span></div><input name="amount" value="1"><input name="active" type="checkbox" checked><table class="table-buyers-prices"><tr><td>Карта</td><td>11.46 ₽</td></tr></table></form>`
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, page)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		_, _ = io.WriteString(w, `{"error":null}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf", 7)
	offer, err := c.Offer(context.Background(), 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(offer.BuyerPrices) != 1 || offer.BuyerPrices[0].Method != "Карта" || offer.BuyerPrices[0].Amount.Minor != 1146 {
		t.Fatalf("%#v", offer.BuyerPrices)
	}
	if err = c.SaveOffer(context.Background(), offer); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body, "Карта") || strings.Contains(body, "11.46") {
		t.Fatalf("body %s", body)
	}
	if strings.Contains(body, "Choices") {
		t.Fatalf("choices %s", body)
	}
}
