package funpay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
)

func TestCalc(t *testing.T) {
	t.Parallel()
	var path, raw string
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		path = r.URL.Path
		body, _ := io.ReadAll(r.Body)
		raw = string(body)
		_, _ = io.WriteString(w, `{"methods":[{"name":"СБП","price":"11.46","unit":"₽","pos":2},{"name":"Карта","price":"10.50","unit":"₽","pos":1}]}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	got, err := c.Calc(context.Background(), 927, " 10 ")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "Карта" || got[0].Price != "10.50" || got[0].Unit != "₽" || got[1].Name != "СБП" {
		t.Fatalf("%#v", got)
	}
	if path != "/lots/calc" {
		t.Fatalf("path %s", path)
	}
	form, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatal(err)
	}
	if form.Get("nodeId") != "927" || form.Get("price") != "10" || form.Get("csrf_token") != "" {
		t.Fatalf("form %v", form)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits %d", hits.Load())
	}
}

func TestCalcArgument(t *testing.T) {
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
	if _, err = c.Calc(context.Background(), 0, "10"); !errors.Is(err, ErrArgument) {
		t.Fatalf("node %v", err)
	}
	if _, err = c.Calc(context.Background(), 927, "  "); !errors.Is(err, ErrArgument) {
		t.Fatalf("price %v", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("hits %d", hits.Load())
	}
}

func TestCalcAPIError(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"error":"нет"}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	_, err := c.Calc(context.Background(), 927, "10")
	var api *APIError
	if !errors.As(err, &api) || api.Message != "нет" {
		t.Fatalf("got %v", err)
	}
}
