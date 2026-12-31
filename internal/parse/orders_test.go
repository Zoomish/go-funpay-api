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
	got, _, err := ParseTrade(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "ABCD" || got[0].User != "buyer" || got[0].Status != "paid" || !got[0].HasPrice || got[0].Price.Minor != 10000 || got[0].Price.Currency != "RUB" {
		t.Fatalf("%#v", got)
	}
}

func TestParseTradeWithoutID(t *testing.T) {
	t.Parallel()
	_, _, err := ParseTrade([]byte(`<a class="tc-item"><div class="tc-user">x</div></a>`))
	if !errors.Is(err, errOrder) {
		t.Fatalf("got %v", err)
	}
	got, _, err := ParseTrade([]byte(`<div class="dyn-table"><a class="tc-item" href="/orders/ONLY/"><br><div class="tc-user">b</div></a></div>`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "ONLY" || got[0].HasPrice {
		t.Fatalf("%#v", got)
	}
	_, _, err = ParseTrade([]byte(`<html><body><p>no table</p></body></html>`))
	if !errors.Is(err, errOrder) {
		t.Fatalf("frame %v", err)
	}
	emptyPage, _, err := ParseTrade([]byte(`<html><body data-app-data="{}"><div class="user-link-name">Zoomish5</div><p>нет заказов</p></body></html>`))
	if err != nil || len(emptyPage) != 0 {
		t.Fatalf("empty page %#v %v", emptyPage, err)
	}
	_, _, err = ParseTrade([]byte(`<html><body data-app-data="{}"><p>login</p></body></html>`))
	if !errors.Is(err, errOrder) {
		t.Fatalf("guest %v", err)
	}
	refunded, _, err := ParseTrade([]byte(`<div class="dyn-table"><a class="tc-item warning" href="/orders/VTWMEWKK/"><div class="tc-user"><div class="media-user-name"><span>yulong8808</span></div><div class="media-user-status">онлайн</div></div><div class="tc-status">Возврат</div><div class="tc-price">10 000.00 <span class="unit">₽</span></div></a></div>`))
	if err != nil || len(refunded) != 1 || refunded[0].ID != "VTWMEWKK" || refunded[0].User != "yulong8808" || refunded[0].Status != "Возврат" || !refunded[0].HasPrice || refunded[0].Price.Minor != 1000000 {
		t.Fatalf("refunded %#v %v", refunded, err)
	}
	empty, _, err := ParseTrade([]byte(`<div class="dyn-table"></div>`))
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty %#v %v", empty, err)
	}
	dated, _, err := ParseTrade([]byte(`<div class="dyn-table"><a class="tc-item" href="/orders/B98UCE6L/"><div class="tc-date"><div class="tc-date-time">вчера, 17:28</div></div><div class="tc-order">#B98UCE6L</div><div class="tc-user">buyer</div><div class="tc-status">Закрыт</div><div class="tc-price">0.83 <span class="unit">$</span></div></a></div>`))
	if err != nil || len(dated) != 1 || dated[0].ID != "B98UCE6L" || dated[0].User != "buyer" || dated[0].Status != "Закрыт" || !dated[0].HasPrice {
		t.Fatalf("dated %#v %v", dated, err)
	}
}

func TestParseOrderFilters(t *testing.T) {
	t.Parallel()
	fields := ParseOrderFilters([]byte(`<div class="form-group extra"><label>Сервер</label><select name="server"><option value="">Все</option><option value="3">EU</option></select></div><input name="side" value="">`))
	if len(fields) != 2 || fields[0].Name != "server" || fields[0].Label != "Сервер" || len(fields[0].Options) != 2 || fields[0].Options[1].Value != "3" || fields[0].Options[1].Text != "EU" || fields[1].Name != "side" {
		t.Fatalf("%#v", fields)
	}
	if got := ParseOrderFilters(nil); len(got) != 0 {
		t.Fatalf("%#v", got)
	}
}
