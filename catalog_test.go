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

func TestGamesNodesCatalog(t *testing.T) {
	t.Parallel()
	const home = `<div class="game-title" data-id="141"><a href="/chips/99/">Roblox</a></div>
<ul class="list-inline" data-id="141"><li><a href="/chips/99/">Робуксы</a></li><li><a href="/lots/927/">Предметы</a></li></ul>`
	const lots = `<div class="showcase-table"><a class="tc-item" data-offer="7" data-online="1"><div class="media-user-name">Ann</div><div class="tc-amount">1</div><div class="tc-price" data-s="11914.460285"><div>11 914.46 ₽</div></div></a><a class="tc-item" data-offer="8" data-online="0"><div class="media-user-name">Bob</div><div class="tc-amount">4</div><div class="tc-price" data-s="1"><div>1 ₽</div></div></a></div>`
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		switch r.URL.Path {
		case "/chips/99/":
			_, _ = io.WriteString(w, lots)
		default:
			_, _ = io.WriteString(w, home)
			if strings.Contains(r.URL.Path, "/lots/") {
				_, _ = io.WriteString(w, lots)
			}
		}
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	games, err := c.Games(context.Background())
	if err != nil || len(games) != 1 || games[0].ID != 141 || games[0].Name != "Roblox" || len(games[0].Nodes) != 2 || !games[0].Nodes[0].Chips || games[0].Nodes[0].ID != 99 || games[0].Nodes[1].Chips || games[0].Nodes[1].ID != 927 {
		t.Fatalf("%#v %v", games, err)
	}
	offers, err := c.Catalog(context.Background(), games[0].Nodes[1])
	if err != nil {
		t.Fatal(err)
	}
	if len(offers) != 2 || offers[0].Seller != "Ann" || !offers[0].Online || offers[0].Price.Minor != 1191446 || offers[1].Online {
		t.Fatalf("%#v", offers)
	}
	chips, err := c.Catalog(context.Background(), games[0].Nodes[0])
	if err != nil || len(chips) != 2 {
		t.Fatalf("%#v %v", chips, err)
	}
	if _, err = c.Catalog(context.Background(), Node{}); !errors.Is(err, ErrArgument) {
		t.Fatalf("catalog arg %v", err)
	}
	joined := strings.Join(paths, " ")
	if !strings.Contains(joined, "/lots/927/") || !strings.Contains(joined, "/chips/99/") {
		t.Fatalf("paths %s", joined)
	}
}
