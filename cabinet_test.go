package funpay

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestOffers(t *testing.T) {
	t.Parallel()
	const page = `<body data-app-data="{}"><div class="user-link-name">me</div><div class="showcase-table">
<a class="tc-item warning" data-offer="5"><div class="tc-desc-text">lot</div><div class="tc-amount">3</div><div class="tc-price" data-s="10"><div>10 ₽</div></div></a>
</div></body>`
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	if _, err := c.Offers(context.Background(), 0); !errors.Is(err, ErrArgument) {
		t.Fatalf("arg %v", err)
	}
	got, err := c.Offers(context.Background(), 927)
	if err != nil {
		t.Fatal(err)
	}
	if path != "/lots/927/trade" || len(got) != 1 || got[0].ID != 5 || got[0].Active || got[0].Price.Minor != 1000 {
		t.Fatalf("path %s %#v", path, got)
	}
}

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

func TestDeleteReview(t *testing.T) {
	t.Parallel()
	var (
		path string
		body string
		hits int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		path = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		_, _ = io.WriteString(w, `{"error":null}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	if err := c.DeleteReview(context.Background(), "  "); !errors.Is(err, ErrArgument) || hits != 0 {
		t.Fatalf("arg %v hits %d", err, hits)
	}
	c.setSession("csrf-test", 42)
	if err := c.DeleteReview(context.Background(), "#EEFNJGR2"); err != nil {
		t.Fatal(err)
	}
	if hits != 1 || path != "/orders/reviewDelete" || !strings.Contains(body, "authorId=42") || !strings.Contains(body, "orderId=EEFNJGR2") || !strings.Contains(body, "csrf_token=csrf-test") || strings.Contains(body, "rating=") {
		t.Fatalf("path %s body %s hits %d", path, body, hits)
	}
}

func TestSendImage(t *testing.T) {
	t.Parallel()
	const png = "\x89PNG\r\n"
	var (
		upload string
		file   []byte
		form   string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/file/addChatImage":
			mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || !strings.HasPrefix(mediaType, "multipart/") {
				t.Errorf("content-type %s", r.Header.Get("Content-Type"))
			}
			reader := multipart.NewReader(r.Body, params["boundary"])
			part, err := reader.NextPart()
			if err != nil {
				t.Errorf("part %v", err)
				return
			}
			upload = part.FormName()
			file, _ = io.ReadAll(part)
			_, _ = io.WriteString(w, `{"fileId":15}`)
		default:
			raw, _ := io.ReadAll(r.Body)
			form = string(raw)
			_, _ = io.WriteString(w, `{"response":{"error":null},"objects":[{"type":"chat_bookmarks","data":{"html":"<div class=\"contact-list\"><a class=\"contact-item\" data-id=\"10\" data-node-msg=\"77\"></a></div>"}}]}`)
		}
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	if _, err := c.SendImage(context.Background(), 10, nil, nil); !errors.Is(err, ErrArgument) {
		t.Fatalf("empty %v", err)
	}
	if _, err := c.SendImage(context.Background(), 0, []byte(png), nil); !errors.Is(err, ErrArgument) {
		t.Fatalf("chat %v", err)
	}
	if _, err := c.SendImage(context.Background(), 10, []byte(png), nil); !errors.Is(err, ErrSession) {
		t.Fatalf("session %v", err)
	}
	c.setSession("csrf-test", 42)
	runner := NewRunner(c)
	got, err := c.SendImage(context.Background(), 10, []byte(png), runner)
	if err != nil {
		t.Fatal(err)
	}
	if upload != "file" || string(file) != png || got.ID != 77 || got.ChatID != 10 {
		t.Fatalf("upload %s file %q got %#v", upload, file, got)
	}
	values, err := url.ParseQuery(form)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Data struct {
			ImageID int64  `json:"image_id"`
			Content string `json:"content"`
		} `json:"data"`
	}
	if err = json.Unmarshal([]byte(values.Get("request")), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Data.ImageID != 15 || payload.Data.Content != "" || strings.Contains(form, png) {
		t.Fatalf("form %s", form)
	}
}

func TestBuyerPricesNotSaved(t *testing.T) {
	t.Parallel()
	const page = `<form class="form-offer-editor"><div class="form-group"><input name="offer_id" value="5"><input name="price" value="10"><span class="form-control-feedback">₽</span></div><input name="amount" value="1"><input name="active" type="checkbox" checked><table class="table-buyers-prices"><tr><td>Карта</td><td>11.46 ₽</td></tr></table></form>`
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, page)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		_, _ = io.WriteString(w, `{"error":null}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf", 7)
	offer, err := c.Offer(context.Background(), 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(offer.BuyerPrices) != 1 || offer.BuyerPrices[0].Method != "Карта" || offer.BuyerPrices[0].Amount.Minor != 1146 {
		t.Fatalf("%#v", offer.BuyerPrices)
	}
	if err = c.SaveOffer(context.Background(), offer); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body, "Карта") || strings.Contains(body, "11.46") {
		t.Fatalf("body %s", body)
	}
}
