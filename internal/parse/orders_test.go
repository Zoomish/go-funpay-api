package parse

import (
	"errors"
	"os"
	"testing"
)

func TestParseTrade(t *testing.T) {
	body, err := os.ReadFile("../../testdata/orders_trade.html")
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseTrade(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "ABCD" || got[0].Buyer != "buyer" || got[0].Status != "paid" || !got[0].HasPrice || got[0].Price.Minor != 10000 || got[0].Price.Currency != "RUB" {
		t.Fatalf("%#v", got)
	}
}

func TestParseTradeWithoutID(t *testing.T) {
	t.Parallel()
	_, err := ParseTrade([]byte(`<a class="tc-item"><div class="tc-user">x</div></a>`))
	if !errors.Is(err, errOrder) {
		t.Fatalf("got %v", err)
	}
	got, err := ParseTrade([]byte(`<div class="dyn-table"><a class="tc-item" href="/orders/ONLY/"><br><div class="tc-user">b</div></a></div>`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "ONLY" || got[0].HasPrice {
		t.Fatalf("%#v", got)
	}
	_, err = ParseTrade([]byte(`<html><body><p>no table</p></body></html>`))
	if !errors.Is(err, errOrder) {
		t.Fatalf("frame %v", err)
	}
	emptyPage, err := ParseTrade([]byte(`<html><body data-app-data="{}"><div class="user-link-name">Zoomish5</div><p>нет заказов</p></body></html>`))
	if err != nil || len(emptyPage) != 0 {
		t.Fatalf("empty page %#v %v", emptyPage, err)
	}
	_, err = ParseTrade([]byte(`<html><body data-app-data="{}"><p>login</p></body></html>`))
	if !errors.Is(err, errOrder) {
		t.Fatalf("guest %v", err)
	}
	refunded, err := ParseTrade([]byte(`<div class="dyn-table"><a class="tc-item warning" href="/orders/VTWMEWKK/"><div class="tc-user"><div class="media-user-name"><span>yulong8808</span></div><div class="media-user-status">онлайн</div></div><div class="tc-status">Возврат</div><div class="tc-price">10 000.00 <span class="unit">₽</span></div></a></div>`))
	if err != nil || len(refunded) != 1 || refunded[0].ID != "VTWMEWKK" || refunded[0].Buyer != "yulong8808" || refunded[0].Status != "Возврат" || !refunded[0].HasPrice || refunded[0].Price.Minor != 1000000 {
		t.Fatalf("refunded %#v %v", refunded, err)
	}
	empty, err := ParseTrade([]byte(`<div class="dyn-table"></div>`))
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty %#v %v", empty, err)
	}
}
