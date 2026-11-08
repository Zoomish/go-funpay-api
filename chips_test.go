package funpay

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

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
