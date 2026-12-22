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

func TestCurrencyRate(t *testing.T) {
	t.Parallel()
	body := readTestdata(t, "testdata/switch_currency.json")
	var path, raw string
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		path = r.URL.Path
		got, _ := io.ReadAll(r.Body)
		raw = string(got)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)

	got, err := c.CurrencyRate(context.Background(), " RUB ")
	if err != nil {
		t.Fatal(err)
	}
	if got.Rate != "87.129" || got.From != "USD" || got.To != "RUB" {
		t.Fatalf("%#v", got)
	}
	if path != "/account/switchCurrency" {
		t.Fatalf("path %s", path)
	}
	if !strings.Contains(raw, "cy=rub") || !strings.Contains(raw, "csrf_token=csrf-test") || !strings.Contains(raw, "confirmed=false") {
		t.Fatalf("form %s", raw)
	}
	if strings.Contains(raw, "confirmed=true") {
		t.Fatalf("confirmed %s", raw)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits %d", hits.Load())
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

func TestCurrencyRateNoModal(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"url":"/"}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf", 7)
	got, err := c.CurrencyRate(context.Background(), "usd")
	if !errors.Is(err, ErrParse) {
		t.Fatalf("got %v %#v", err, got)
	}
	if got != (CurrencyRate{}) {
		t.Fatalf("rate %#v", got)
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
