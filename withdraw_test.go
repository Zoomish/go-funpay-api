package funpay

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWithdrawArgument(t *testing.T) {
	t.Parallel()
	c, err := New(Options{GoldenKey: "k", UserAgent: "ua"})
	if err != nil {
		t.Fatal(err)
	}
	if err = c.Withdraw(context.Background(), Money{Minor: 100, Currency: "RUB"}, "nope", "addr"); err == nil || !strings.Contains(err.Error(), "wallet") {
		t.Fatalf("wallet %v", err)
	}
	if err = c.Withdraw(context.Background(), Money{Minor: 100, Currency: "RUB"}, WalletFPS, "  "); err == nil || !strings.Contains(err.Error(), "address") {
		t.Fatalf("address %v", err)
	}
}

func TestWithdraw(t *testing.T) {
	t.Parallel()
	var path, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		_, _ = io.WriteString(w, `{"error":false}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf", 7)
	if err := c.Withdraw(context.Background(), Money{Minor: 150, Currency: "RUB"}, WalletFPS, "4111"); err != nil || path != "/withdraw/withdraw" || !strings.Contains(body, "amount_int=1.50") || !strings.Contains(body, "ext_currency_id="+WalletFPS) {
		t.Fatalf("withdraw %v %s %s", err, path, body)
	}
}
