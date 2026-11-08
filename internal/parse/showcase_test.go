package parse

import (
	"errors"
	"strings"
	"testing"
)

func TestParseMyOffers(t *testing.T) {
	t.Parallel()
	const page = `<body data-app-data="{}">
<div class="user-link-name">Zoomish5</div>
<div class="tc showcase-table">
<div class="tc-header"><div class="tc-desc">Описание</div></div>
<a class="tc-item warning" data-offer="81574873" href="https://funpay.com/lots/offerEdit?node=927&amp;offer=81574873">
<div class="tc-desc"><div class="tc-desc-text">test-delete-api, Предметы</div></div>
<div class="tc-amount hidden-xxs">1</div>
<div class="tc-price" data-s="100"><div>100.00 <span class="unit">₽</span></div></div>
</a>
<a class="tc-item" data-offer="78292623">
<div class="tc-desc"><div class="tc-desc-text">dragon</div></div>
<div class="tc-amount">0</div>
<div class="tc-price" data-s="10000"><div>10 000 <span class="unit">₽</span></div></div>
</a>
</div></body>`
	got, err := ParseMyOffers([]byte(page))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != 81574873 || got[0].Active || got[0].Amount != 1 || got[0].Price.Minor != 10000 || got[0].Price.Currency != "RUB" || !strings.Contains(got[0].Title, "test-delete-api") {
		t.Fatalf("first %#v", got)
	}
	if !got[1].Active || got[1].Amount != 0 || got[1].Price.Minor != 1000000 || got[1].Title != "dragon" {
		t.Fatalf("second %#v", got[1])
	}
	empty, err := ParseMyOffers([]byte(`<body data-app-data="{}"><div class="user-link-name">Zoomish5</div><p>нет лотов</p></body>`))
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty %#v %v", empty, err)
	}
	if _, err = ParseMyOffers([]byte(`<html><body><p>чужая</p></body></html>`)); !errors.Is(err, errPage) {
		t.Fatalf("foreign %v", err)
	}
}

func TestParseCatalog(t *testing.T) {
	t.Parallel()
	const page = `<div class="tc showcase-table">
<a class="tc-item" data-offer="70569034" data-online="1" data-auto="1" data-f-platform="pc" href="https://funpay.com/lots/offer?id=70569034">
<div class="tc-desc-text">guide</div>
<div class="media-user-name"><a href="/users/1/">Seller</a></div>
<div class="media-user-status">онлайн</div>
<div class="tc-amount">2</div>
<div class="tc-price" data-s="11914.460285"><div>11 914.46 <span class="unit">₽</span></div></div>
</a>
<a class="tc-item" data-offer="8" data-online="0">
<div class="media-user-name">Off</div>
<div class="tc-amount">1</div>
<div class="tc-price" data-s="10"><div>10 <span class="unit">$</span></div></div>
</a>
</div>`
	got, err := ParseCatalog([]byte(page))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || !got[0].Online || !got[0].Auto || got[0].Title != "guide" || got[0].Traits["platform"] != "pc" || got[0].Seller != "Seller" || got[0].Price.Minor != 1191446 || got[0].Amount != 2 || got[1].Online || got[1].Auto || got[1].Price.Currency != "USD" || got[1].Price.Minor != 1000 {
		t.Fatalf("%#v", got)
	}
	plain, err := ParseCatalog([]byte(`<div class="showcase-table"><div class="tc-header"><div class="tc-desc">Описание</div><div class="tc-price">Цена</div></div><a class="tc-item" data-offer="9" data-online="1" data-auto="1"><div class="tc-desc-text">guide</div><div class="media-user-name">A</div><div class="tc-price" data-s="1.16"><div>1.16 <span class="unit">₽</span></div></div></a></div>`))
	if err != nil || len(plain) != 1 || plain[0].Amount != 0 || !plain[0].Auto || plain[0].Price.Minor != 116 {
		t.Fatalf("no amount column %#v %v", plain, err)
	}
	if _, err = ParseCatalog([]byte(`<div class="showcase-table"><div class="tc-header"><div class="tc-amount">Наличие</div></div><a class="tc-item" data-offer="1"><div class="media-user-name">A</div><div class="tc-price" data-s="10"><div>10 ₽</div></div></a></div>`)); !errors.Is(err, errPage) {
		t.Fatalf("missing amount %v", err)
	}
	if _, err = ParseCatalog([]byte(`<div class="showcase-table"><a class="tc-item" data-offer="1"><div class="media-user-name">A</div><div class="tc-amount">1</div><div class="tc-price"><div>10 ₽</div></div></a></div>`)); !errors.Is(err, errPage) {
		t.Fatalf("data-s %v", err)
	}
	if _, err = ParseCatalog([]byte(`<p>нет витрины</p>`)); !errors.Is(err, errPage) {
		t.Fatalf("foreign %v", err)
	}
	empty, err := ParseCatalog([]byte(`<div class="showcase-table"></div>`))
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty %#v %v", empty, err)
	}
}

func TestParseGames(t *testing.T) {
	t.Parallel()
	const page = `<div class="promo-game-item">
<div class="game-title" data-id="141"><a href="https://funpay.com/chips/99/">Roblox</a></div>
<ul class="list-inline" data-id="141"><li><a href="https://funpay.com/chips/99/">Робуксы</a></li> <li><a href="https://funpay.com/en/lots/401/">Аккаунты</a></li></ul>
</div>
<div class="game-title" data-id="44"><a href="https://funpay.com/lots/87/">GTA</a></div>`
	games, nodes, err := ParseGames([]byte(page))
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 2 || games[0].ID != 141 || games[0].Name != "Roblox" || games[1].Name != "GTA" {
		t.Fatalf("games %#v", games)
	}
	if len(nodes) != 2 || !nodes[0].Chips || nodes[0].ID != 99 || nodes[0].GameID != 141 || nodes[1].Chips || nodes[1].ID != 401 || nodes[1].Name != "Аккаунты" {
		t.Fatalf("nodes %#v", nodes)
	}
}

func TestParseBuyerPrices(t *testing.T) {
	t.Parallel()
	empty, err := ParseBuyerPrices([]byte(`<table class="table-buyers-prices"><tbody></tbody></table>`))
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty %#v %v", empty, err)
	}
	none, err := ParseBuyerPrices([]byte(`<form></form>`))
	if err != nil || none != nil {
		t.Fatalf("missing %#v %v", none, err)
	}
	got, err := ParseBuyerPrices([]byte(`<table class="table-buyers-prices"><tbody><tr><td>Карта</td><td>11 914.46 <span class="unit">₽</span></td></tr><tr><td>СБП</td><td>11 900 ₽</td></tr></tbody></table>`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Method != "Карта" || got[0].Amount.Minor != 1191446 || got[1].Method != "СБП" || got[1].Amount.Minor != 1190000 {
		t.Fatalf("%#v", got)
	}
}

func TestParseMajor(t *testing.T) {
	t.Parallel()
	got, err := ParseMajor("11914.460285", "RUB")
	if err != nil || got.Minor != 1191446 {
		t.Fatalf("%#v %v", got, err)
	}
	got, err = ParseMajor("11914.465", "RUB")
	if err != nil || got.Minor != 1191447 {
		t.Fatalf("round %#v %v", got, err)
	}
	if _, err = ParseMajor("1,50", "RUB"); !errors.Is(err, errMoney) {
		t.Fatalf("%v", err)
	}
}
