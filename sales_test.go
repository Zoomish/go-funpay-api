package funpay

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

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

func TestPurchasesEmpty(t *testing.T) {
	t.Parallel()
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_, _ = io.WriteString(w, `<div class="dyn-table"></div>`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	list, err := c.Purchases(context.Background(), "")
	if err != nil || path != "/orders/" || len(list.Orders) != 0 {
		t.Fatalf("purchases %v %s %#v", err, path, list)
	}
}
