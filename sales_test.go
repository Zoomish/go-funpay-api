package funpay

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestSalesDoesNotInventOfferOrPaid(t *testing.T) {
	t.Parallel()
	const page = `<div class="dyn-table"><a class="tc-item" href="/orders/B98UCE6L/"><div class="tc-date"><div class="tc-date-time">вчера, 17:28</div><div class="tc-date-left">9 часов назад</div></div><div class="tc-order">#B98UCE6L</div><div class="order-desc"><div>50 звёзд, По username, Zoomish</div><div class="text-muted">Telegram, Звёзды</div></div><div class="tc-user">buyer</div><div class="tc-status">Закрыт</div><div class="tc-price">0.83 <span class="unit">$</span></div></a></div>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	list, err := c.Sales(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Orders) != 1 || list.Orders[0].ID != "B98UCE6L" || list.Orders[0].User != "buyer" || list.Orders[0].Status != "Закрыт" || !list.Orders[0].HasPrice {
		t.Fatalf("%#v", list.Orders)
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

func TestFilterSales(t *testing.T) {
	t.Parallel()
	var path, query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		query = r.URL.RawQuery
		switch path {
		case "/orders/filters":
			_, _ = io.WriteString(w, `<label>Сервер</label><select name="server"><option value="3">EU</option></select>`)
		default:
			_, _ = io.WriteString(w, `<div class="dyn-table"><a class="tc-item" href="/orders/ABCD/"><div class="tc-user">buyer</div><div class="tc-status">paid</div></a></div>`)
		}
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	if _, err := c.OrderFilters(context.Background(), 0, 1); err == nil {
		t.Fatal("argument")
	}
	fields, err := c.OrderFilters(context.Background(), 141, 927)
	if err != nil || path != "/orders/filters" || query != "game=141&section=927" || len(fields) != 1 || fields[0].Name != "server" || fields[0].Options[0].Value != "3" {
		t.Fatalf("%v %s %s %#v", err, path, query, fields)
	}
	list, err := c.FilterSales(context.Background(), 141, 927, map[string]string{"server": "3", "game": "no"})
	if err != nil || path != "/orders/trade" || !strings.Contains(query, "game=141") || !strings.Contains(query, "section=927") || !strings.Contains(query, "server=3") || strings.Contains(query, "game=no") || len(list.Orders) != 1 {
		t.Fatalf("%v %s %s %#v", err, path, query, list)
	}
}
