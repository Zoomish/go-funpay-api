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

func TestCmpDecimal(t *testing.T) {
	t.Parallel()
	order, err := cmpDecimal("10000", "10000.00")
	if err != nil || order != 0 {
		t.Fatalf("%d %v", order, err)
	}
	order, err = cmpDecimal("10 001", "10000,5")
	if err != nil || order <= 0 {
		t.Fatalf("%d %v", order, err)
	}
}

func TestChipsSave(t *testing.T) {
	t.Parallel()
	var path, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		if r.URL.Path == "/chips/6/trade" {
			_, _ = io.WriteString(w, `<form action="/chips/saveOffers"><input name="game" value="141"></form>`)
			return
		}
		_, _ = io.WriteString(w, `{"error":false}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf", 7)
	chips, err := c.Chips(context.Background(), 6)
	if err != nil || chips.Fields["game"] != "141" {
		t.Fatalf("chips %v %#v", err, chips)
	}
	if err = c.SaveChips(context.Background(), chips); err != nil || path != "/chips/saveOffers" || !strings.Contains(body, "game=141") {
		t.Fatalf("save chips %v %s %s", err, path, body)
	}
}

func TestSaveChipsPriceLimit(t *testing.T) {
	t.Parallel()
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = io.WriteString(w, `{"error":false}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf", 7)
	form := ChipForm{
		NodeID: 6,
		Fields: map[string]string{"offers[1][2][price]": "101"},
		Limits: map[string]ChipPriceLimit{"offers[1][2][price]": {Max: "100"}},
	}
	if err := c.SaveChips(context.Background(), form); !errors.Is(err, ErrArgument) || hits != 0 {
		t.Fatalf("high %v hits %d", err, hits)
	}
	form.Fields["offers[1][2][price]"] = "100"
	if err := c.SaveChips(context.Background(), form); err != nil || hits != 1 {
		t.Fatalf("edge %v hits %d", err, hits)
	}
}
