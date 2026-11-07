package funpay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
)

func TestProfile(t *testing.T) {
	t.Parallel()
	body := readTestdata(t, "testdata/home_profile.html")
	var path atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path.Store(r.URL.Path)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{Locale: LocaleEN})

	got, err := c.Profile(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID != 42 || got.Username != "seller" || got.Locale != LocaleRU {
		t.Fatalf("%#v", got)
	}
	if got.Balance.Minor != 125050 || got.Balance.Currency != "RUB" {
		t.Fatalf("balance %#v", got.Balance)
	}
	csrf, id := c.session()
	if csrf != "csrf-from-home" || id != 42 {
		t.Fatalf("session %q %d", csrf, id)
	}
	if c.locale != LocaleEN {
		t.Fatalf("client locale %s", c.locale)
	}
	if path.Load() != "/en/" {
		t.Fatalf("path %v", path.Load())
	}
}

func TestProfileMissingBadge(t *testing.T) {
	t.Parallel()
	const page = `<html><body data-app-data='{"userId":7,"csrf-token":"kept","locale":"ru"}'><div class="user-link-name">seller</div></body></html>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	got, err := c.Profile(context.Background())
	if !errors.Is(err, ErrParse) {
		t.Fatalf("got %v profile %#v", err, got)
	}
	if got != (Profile{}) {
		t.Fatalf("profile %#v", got)
	}
	csrf, id := c.session()
	if csrf != "kept" || id != 7 {
		t.Fatalf("session %q %d", csrf, id)
	}
}

func TestBalance(t *testing.T) {
	t.Parallel()
	body := readTestdata(t, "testdata/offer_balance.html")
	var ru, en atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.URL.Path + "?" + r.URL.RawQuery
		if _, ok := ru.Load().(string); !ok {
			ru.Store(got)
		} else {
			en.Store(got)
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)

	c := testClient(t, srv, Options{})
	got, err := c.Balance(context.Background(), 15)
	if err != nil {
		t.Fatal(err)
	}
	if got.RUB.Total.Minor != 125050 || got.RUB.Available.Minor != 100050 {
		t.Fatalf("rub %#v", got.RUB)
	}
	if got.USD.Total.Minor != 1000 || got.USD.Available.Minor != 925 {
		t.Fatalf("usd %#v", got.USD)
	}
	if got.EUR.Total.Minor != 800 || got.EUR.Available.Minor != 750 {
		t.Fatalf("eur %#v", got.EUR)
	}
	if got.RUB.Total.Currency != "RUB" || got.USD.Available.Currency != "USD" || got.EUR.Total.Currency != "EUR" {
		t.Fatalf("%#v", got)
	}
	if ru.Load() != "/lots/offer?id=15" {
		t.Fatalf("ru %v", ru.Load())
	}

	enClient := testClient(t, srv, Options{Locale: LocaleEN})
	if _, err = enClient.Balance(context.Background(), 15); err != nil {
		t.Fatal(err)
	}
	if en.Load() != "/en/lots/offer?id=15" {
		t.Fatalf("en %v", en.Load())
	}
}

func TestBalanceMissingAttribute(t *testing.T) {
	t.Parallel()
	const page = `<select name="method" data-balance-total-rub="1" data-balance-rub="1" data-balance-total-usd="1" data-balance-usd="1" data-balance-total-eur="1"></select>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	got, err := c.Balance(context.Background(), 1)
	if !errors.Is(err, ErrParse) {
		t.Fatalf("got %v balance %#v", err, got)
	}
}

func TestBalanceOfferID(t *testing.T) {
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
	if _, err = c.Balance(context.Background(), 0); err == nil {
		t.Fatal("expected error")
	}
	if hits.Load() != 0 {
		t.Fatalf("hits %d", hits.Load())
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return body
}
