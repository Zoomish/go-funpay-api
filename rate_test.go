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

const usdHome = `<div class="game-title" data-id="141"><a href="/lots/927/">Roblox</a></div>
<ul class="list-inline" data-id="141"><li><a href="/lots/927/">Предметы</a></li></ul>
<a href="javascript:void(0)" data-cy="eur" class="user-cy-switcher menu-item-currency">Евро</a>
<a href="javascript:void(0)" data-cy="rub" class="user-cy-switcher menu-item-currency">Рубли</a>`

const rubHome = `<div class="game-title" data-id="141"><a href="/lots/927/">Roblox</a></div>
<ul class="list-inline" data-id="141"><li><a href="/lots/927/">Предметы</a></li></ul>
<a href="javascript:void(0)" data-cy="usd" class="user-cy-switcher menu-item-currency">Доллары</a>
<a href="javascript:void(0)" data-cy="eur" class="user-cy-switcher menu-item-currency">Евро</a>`

const usdCalc = `{"methods":[{"name":"Банковская карта RU","price":"10 573.96","unit":"₽","pos":1},{"name":"Банковская карта RU","price":"122.34","unit":"$","pos":2},{"name":"Банковская карта RU","price":"110.12","unit":"€","pos":3}]}`

const rubCalc = `{"methods":[{"name":"Банковская карта RU","price":"114.89","unit":"₽","pos":1},{"name":"Банковская карта RU","price":"1.33","unit":"$","pos":2},{"name":"Банковская карта RU","price":"1.24","unit":"€","pos":3}]}`

func TestCurrencyRate(t *testing.T) {
	t.Parallel()
	var calcPath, calcRaw string
	var hits, switched atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch {
		case r.URL.Path == "/account/switchCurrency":
			switched.Add(1)
			_, _ = io.WriteString(w, `{"url":"/"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/":
			_, _ = io.WriteString(w, usdHome)
		case r.URL.Path == "/lots/calc":
			calcPath = r.URL.Path
			raw, _ := io.ReadAll(r.Body)
			calcRaw = string(raw)
			_, _ = io.WriteString(w, usdCalc)
		default:
			t.Errorf("path %s", r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)

	got, err := c.CurrencyRate(context.Background(), " RUB ")
	if err != nil {
		t.Fatal(err)
	}
	if got.From != "USD" || got.To != "RUB" {
		t.Fatalf("%#v", got)
	}
	if got.Rate == "" || got.Rate[0] < '1' || got.Rate[0] > '9' {
		t.Fatalf("rate %q", got.Rate)
	}
	if calcPath != "/lots/calc" {
		t.Fatalf("calc path %s", calcPath)
	}
	if !strings.Contains(calcRaw, "nodeId=927") || !strings.Contains(calcRaw, "price=100.00") {
		t.Fatalf("calc form %s", calcRaw)
	}
	if switched.Load() != 0 {
		t.Fatalf("switched %d", switched.Load())
	}
	if hits.Load() != 2 {
		t.Fatalf("hits %d", hits.Load())
	}
}

func TestCurrencyRateCabinetRUB(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/account/switchCurrency" {
			t.Errorf("switch")
		}
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, rubHome)
			return
		}
		_, _ = io.WriteString(w, rubCalc)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf", 7)
	got, err := c.CurrencyRate(context.Background(), "rub")
	if !errors.Is(err, ErrParse) {
		t.Fatalf("got %v %#v", err, got)
	}
}

func TestCurrencyRateNoPair(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, usdHome)
			return
		}
		_, _ = io.WriteString(w, `{"methods":[{"name":"СБП (оплата по QR)","price":"109.98","unit":"₽","pos":1}]}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf", 7)
	got, err := c.CurrencyRate(context.Background(), "rub")
	if !errors.Is(err, ErrParse) {
		t.Fatalf("got %v %#v", err, got)
	}
}

func TestCurrencyRateArgument(t *testing.T) {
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
	c.setSession("csrf", 7)
	if _, err = c.CurrencyRate(context.Background(), "btc"); !errors.Is(err, ErrArgument) {
		t.Fatalf("btc %v", err)
	}
	if _, err = c.CurrencyRate(context.Background(), " "); !errors.Is(err, ErrArgument) {
		t.Fatalf("empty %v", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("hits %d", hits.Load())
	}
}

func TestCurrencyRateSession(t *testing.T) {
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
	if _, err = c.CurrencyRate(context.Background(), "rub"); !errors.Is(err, ErrSession) {
		t.Fatalf("session %v", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("hits %d", hits.Load())
	}
}

func TestSwitchCurrency(t *testing.T) {
	t.Parallel()
	var path, raw string
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		path = r.URL.Path
		got, _ := io.ReadAll(r.Body)
		raw = string(got)
		_, _ = io.WriteString(w, `{"url":"/"}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	if err := c.SwitchCurrency(context.Background(), " USD "); err != nil {
		t.Fatal(err)
	}
	if path != "/account/switchCurrency" {
		t.Fatalf("path %s", path)
	}
	if !strings.Contains(raw, "cy=usd") || !strings.Contains(raw, "csrf_token=csrf-test") || !strings.Contains(raw, "confirmed=true") {
		t.Fatalf("form %s", raw)
	}
	if strings.Contains(raw, "confirmed=false") {
		t.Fatalf("confirmed %s", raw)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits %d", hits.Load())
	}
}

func TestSwitchCurrencyArgument(t *testing.T) {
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
	c.setSession("csrf", 7)
	if err = c.SwitchCurrency(context.Background(), "btc"); !errors.Is(err, ErrArgument) {
		t.Fatalf("btc %v", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("hits %d", hits.Load())
	}
}

func TestSwitchCurrencySession(t *testing.T) {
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
	if err = c.SwitchCurrency(context.Background(), "eur"); !errors.Is(err, ErrSession) {
		t.Fatalf("session %v", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("hits %d", hits.Load())
	}
}
