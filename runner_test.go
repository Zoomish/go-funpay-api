package funpay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestPollTwoTicks(t *testing.T) {
	t.Parallel()
	tick1 := readTestdata(t, "testdata/runner_tick1.json")
	tick2 := readTestdata(t, "testdata/runner_tick2.json")
	trade1 := readTestdata(t, "testdata/orders_trade.html")
	trade2 := readTestdata(t, "testdata/orders_trade_next.html")
	var runners [][]byte
	var posts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/runner/":
			if r.Method != http.MethodPost {
				t.Errorf("method %s", r.Method)
			}
			if r.Header.Get("X-Requested-With") != "XMLHttpRequest" {
				t.Errorf("xhr %q", r.Header.Get("X-Requested-With"))
			}
			body, _ := io.ReadAll(r.Body)
			form, err := url.ParseQuery(string(body))
			if err != nil {
				t.Errorf("form %v", err)
			}
			if form.Get("csrf_token") != "csrf-test" || form.Get("request") != "false" {
				t.Errorf("form %v", form)
			}
			objects := form.Get("objects")
			if !strings.Contains(objects, `"type":"chat_bookmarks"`) || !strings.Contains(objects, `"id":42`) {
				t.Errorf("objects %s", objects)
			}
			if strings.Contains(r.URL.Path, "/en/") {
				t.Errorf("locale prefix on runner %s", r.URL.Path)
			}
			n := posts.Add(1)
			if n == 1 && (strings.Contains(objects, "bm1") || strings.Contains(objects, "oc1")) {
				t.Errorf("first tag %s", objects)
			}
			if n == 2 && (!strings.Contains(objects, "bm1") || !strings.Contains(objects, "oc1")) {
				t.Errorf("next tag %s", objects)
			}
			runners = append(runners, body)
			if n == 1 {
				_, _ = w.Write(tick1)
				return
			}
			_, _ = w.Write(tick2)
		case r.URL.Path == "/en/orders/trade":
			if posts.Load() == 1 && len(runners) == 1 {
				_, _ = w.Write(trade1)
				return
			}
			_, _ = w.Write(trade2)
		default:
			t.Errorf("path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{Locale: LocaleEN})
	c.setSession("csrf-test", 42)
	runner := NewRunner(c)

	events, err := runner.Poll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if events != nil {
		t.Fatalf("baseline %#v", events)
	}
	events, err = runner.Poll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("%#v", events)
	}
	var sawOrder, sawMessage bool
	for _, event := range events {
		switch event.Kind {
		case EventNewOrder:
			sawOrder = true
			if event.Order == nil || event.Order.ID != "NEWID" || event.Order.User != "buyer-two" || event.Order.Price.Minor != 5000 {
				t.Fatalf("order %#v", event.Order)
			}
		case EventNewMessage:
			sawMessage = true
			if event.Message == nil || event.Message.ChatID != 10 || event.Message.MessageID != 101 || event.Message.Text != "next" || event.Message.Author != "Alice" {
				t.Fatalf("message %#v", event.Message)
			}
		default:
			t.Fatalf("kind %d", event.Kind)
		}
	}
	if !sawOrder || !sawMessage {
		t.Fatalf("%#v", events)
	}
	events, err = runner.Poll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("third %#v", events)
	}
}

func TestPollStatusChangeIsQuiet(t *testing.T) {
	t.Parallel()
	tick := readTestdata(t, "testdata/runner_tick1.json")
	paid := readTestdata(t, "testdata/orders_trade.html")
	closed := []byte(`<div class="dyn-table"><a class="tc-item" data-order="ABCD" href="/orders/ABCD/"><br><div class="tc-user">buyer</div><div class="tc-status">closed</div><div class="tc-price">100,00 ₽</div></a></div>`)
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/runner/" {
			_, _ = w.Write(tick)
			return
		}
		if n.Add(1) == 1 {
			_, _ = w.Write(paid)
			return
		}
		_, _ = w.Write(closed)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	runner := NewRunner(c)
	if _, err := runner.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	events, err := runner.Poll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("%#v", events)
	}
}

func TestPollRememberOutgoing(t *testing.T) {
	t.Parallel()
	tick1 := readTestdata(t, "testdata/runner_tick1.json")
	tick2 := readTestdata(t, "testdata/runner_tick2.json")
	trade := readTestdata(t, "testdata/orders_trade.html")
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/runner/" {
			if n.Add(1) == 1 {
				_, _ = w.Write(tick1)
				return
			}
			_, _ = w.Write(tick2)
			return
		}
		_, _ = w.Write(trade)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	runner := NewRunner(c)
	if _, err := runner.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	runner.RememberOutgoing(10, 101)
	events, err := runner.Poll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("%#v", events)
	}
}

func TestPollKeepsSnapshotAfterParseError(t *testing.T) {
	t.Parallel()
	tick1 := readTestdata(t, "testdata/runner_tick1.json")
	trade := readTestdata(t, "testdata/orders_trade.html")
	badChat := []byte(`{"objects":[{"type":"chat_bookmarks","tag":"bm1","data":{"html":"<div class='contact-list'><a class='contact-item'></a></div>"}},{"type":"orders_counters","tag":"oc1","data":{"seller":1}}]}`)
	badOrder := []byte(`<a class="tc-item"><div class="tc-user">x</div></a>`)
	var mode atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/runner/" {
			if mode.Load() == 1 {
				_, _ = w.Write(badChat)
				return
			}
			_, _ = w.Write(tick1)
			return
		}
		if mode.Load() == 2 {
			_, _ = w.Write(badOrder)
			return
		}
		_, _ = w.Write(trade)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	runner := NewRunner(c)
	if events, err := runner.Poll(context.Background()); err != nil || events != nil {
		t.Fatalf("base %v %#v", err, events)
	}
	mode.Store(1)
	if _, err := runner.Poll(context.Background()); !errors.Is(err, ErrParse) {
		t.Fatalf("chat %v", err)
	}
	mode.Store(0)
	if events, err := runner.Poll(context.Background()); err != nil || len(events) != 0 {
		t.Fatalf("kept chat %v %#v", err, events)
	}
	mode.Store(2)
	if _, err := runner.Poll(context.Background()); !errors.Is(err, ErrParse) {
		t.Fatalf("order %v", err)
	}
	mode.Store(0)
	if events, err := runner.Poll(context.Background()); err != nil || len(events) != 0 {
		t.Fatalf("kept order %v %#v", err, events)
	}
}

func TestPollRequiresSession(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	hc := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		hits.Add(1)
		return nil, errors.New("called")
	})}
	c, err := New(Options{GoldenKey: "k", UserAgent: "ua", HTTPClient: hc})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = NewRunner(c).Poll(context.Background()); !errors.Is(err, ErrSession) {
		t.Fatalf("got %v", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("hits %d", hits.Load())
	}
}

func TestPollAndRememberRace(t *testing.T) {
	tick := readTestdata(t, "testdata/runner_tick1.json")
	trade := readTestdata(t, "testdata/orders_trade.html")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/runner/" {
			_, _ = w.Write(tick)
			return
		}
		_, _ = w.Write(trade)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	runner := NewRunner(c)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if _, err := runner.Poll(context.Background()); err != nil {
			t.Errorf("poll: %v", err)
		}
	}()
	go func() {
		defer wg.Done()
		runner.RememberOutgoing(10, 101)
	}()
	wg.Wait()
}

func TestPollRebuildsCSRF(t *testing.T) {
	t.Parallel()
	tick := readTestdata(t, "testdata/runner_tick1.json")
	trade := readTestdata(t, "testdata/orders_trade.html")
	home := readTestdata(t, "testdata/home.html")
	var posts atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("POST /runner/", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		if posts.Add(1) == 1 {
			http.Redirect(w, r, "/account/login", http.StatusFound)
			return
		}
		if form.Get("csrf_token") != "csrf-from-home" {
			t.Errorf("csrf %q", form.Get("csrf_token"))
		}
		_, _ = w.Write(tick)
	})
	mux.HandleFunc("GET /account/login", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "login")
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(home)
	})
	mux.HandleFunc("GET /orders/trade", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(trade)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("old-csrf", 42)
	if _, err := NewRunner(c).Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if posts.Load() != 2 {
		t.Fatalf("posts %d", posts.Load())
	}
	csrf, id := c.session()
	if csrf != "csrf-from-home" || id != 42 {
		t.Fatalf("session %s %d", csrf, id)
	}
}

func TestPollQuietSecondTick(t *testing.T) {
	t.Parallel()
	tick := readTestdata(t, "testdata/runner_tick1.json")
	trade := readTestdata(t, "testdata/orders_trade.html")
	var n atomic.Int32
	var tradeHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/runner/":
			if n.Add(1) == 1 {
				_, _ = w.Write(tick)
				return
			}
			_, _ = io.WriteString(w, `{"objects":[],"response":false}`)
		case "/orders/trade":
			tradeHits.Add(1)
			_, _ = w.Write(trade)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	runner := NewRunner(c)
	if events, err := runner.Poll(context.Background()); err != nil || events != nil {
		t.Fatalf("first %v %#v", err, events)
	}
	if events, err := runner.Poll(context.Background()); err != nil || events != nil {
		t.Fatalf("quiet %v %#v", err, events)
	}
	if tradeHits.Load() != 1 {
		t.Fatalf("trade gets %d", tradeHits.Load())
	}
}

func TestPollOutgoingBeforeSnapshot(t *testing.T) {
	t.Parallel()
	const empty = `{"objects":[{"type":"chat_bookmarks","tag":"a","data":{"html":"<div class=\"contact-list\"></div>"}},{"type":"orders_counters","tag":"b","data":{"seller":0}}]}`
	const back = `{"objects":[{"type":"chat_bookmarks","tag":"a","data":{"html":"<div class=\"contact-list\"><a class=\"contact-item\" data-id=\"99\" data-node-msg=\"7\"><div class=\"contact-item-message\">hi</div></a></div>"}},{"type":"orders_counters","tag":"b","data":{"seller":0}}]}`
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/orders/trade" {
			_, _ = io.WriteString(w, `<div class="dyn-table"></div>`)
			return
		}
		if n.Add(1) == 1 {
			_, _ = io.WriteString(w, empty)
			return
		}
		_, _ = io.WriteString(w, back)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	runner := NewRunner(c)
	if _, err := runner.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	runner.RememberOutgoing(99, 7)
	events, err := runner.Poll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("%#v", events)
	}
}

func TestPollEmptyBookmarkText(t *testing.T) {
	t.Parallel()
	page := func(id int64, text string) []byte {
		html := fmt.Sprintf(`<div class="contact-list"><a class="contact-item" data-id="10" data-node-msg="%d"><div class="contact-item-message">%s</div></a></div>`, id, text)
		raw, _ := json.Marshal(map[string]any{
			"objects": []any{
				map[string]any{"type": "chat_bookmarks", "tag": "a", "data": map[string]any{"html": html}},
				map[string]any{"type": "orders_counters", "tag": "b", "data": map[string]any{"seller": 0}},
			},
		})
		return raw
	}
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/orders/trade" {
			_, _ = io.WriteString(w, `<div class="dyn-table"></div>`)
			return
		}
		switch n.Add(1) {
		case 1:
			_, _ = w.Write(page(5, "old"))
		case 2:
			_, _ = w.Write(page(9, ""))
		default:
			_, _ = w.Write(page(8, "later"))
		}
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	runner := NewRunner(c)
	if _, err := runner.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	events, err := runner.Poll(context.Background())
	if err != nil || len(events) != 0 {
		t.Fatalf("empty %v %#v", err, events)
	}
	events, err = runner.Poll(context.Background())
	if err != nil || len(events) != 0 {
		t.Fatalf("older %v %#v", err, events)
	}
}

func TestPollPurchases(t *testing.T) {
	t.Parallel()
	tick := readTestdata(t, "testdata/runner_tick1.json")
	trade := readTestdata(t, "testdata/orders_trade.html")
	const buy1 = `<div class="dyn-table"><a class="tc-item" data-order="BUY1" href="/orders/BUY1/"><div class="tc-user">seller</div><div class="tc-status">paid</div><div class="tc-price">10,00 ₽</div></a></div>`
	const buy2 = `<div class="dyn-table"><a class="tc-item" data-order="BUY1" href="/orders/BUY1/"><div class="tc-user">seller</div><div class="tc-status">paid</div><div class="tc-price">10,00 ₽</div></a><a class="tc-item" data-order="BUY2" href="/orders/BUY2/"><div class="tc-user">seller</div><div class="tc-status">paid</div><div class="tc-price">20,00 ₽</div></a></div>`
	var purchases atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/runner/":
			_, _ = w.Write(tick)
		case "/orders/trade":
			_, _ = w.Write(trade)
		case "/orders/":
			if purchases.Add(1) == 1 {
				_, _ = io.WriteString(w, buy1)
				return
			}
			_, _ = io.WriteString(w, buy2)
		default:
			t.Errorf("path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	runner := NewRunner(c)
	if events, err := runner.Poll(context.Background()); err != nil || events != nil || purchases.Load() != 0 {
		t.Fatalf("sales %v %#v purchases %d", err, events, purchases.Load())
	}
	runner.WatchPurchases(true)
	if events, err := runner.Poll(context.Background()); err != nil || len(events) != 0 || purchases.Load() != 1 {
		t.Fatalf("baseline %v %#v purchases %d", err, events, purchases.Load())
	}
	events, err := runner.Poll(context.Background())
	if err != nil || len(events) != 1 || !events[0].Purchase || events[0].Order == nil || events[0].Order.ID != "BUY2" {
		t.Fatalf("purchase %v %#v", err, events)
	}
}

func TestPollBusy(t *testing.T) {
	t.Parallel()
	tick := readTestdata(t, "testdata/runner_tick1.json")
	trade := readTestdata(t, "testdata/orders_trade.html")
	started := make(chan struct{})
	release := make(chan struct{})
	var held atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/runner/":
			if held.CompareAndSwap(false, true) {
				close(started)
				<-release
			}
			_, _ = w.Write(tick)
		case "/orders/trade":
			_, _ = w.Write(trade)
		default:
			t.Errorf("path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	runner := NewRunner(c)
	done := make(chan error, 1)
	go func() {
		_, err := runner.Poll(context.Background())
		done <- err
	}()
	<-started
	if _, err := runner.Poll(context.Background()); !errors.Is(err, ErrPollBusy) {
		t.Fatalf("busy %v", err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestPollAcceptsPartialObjects(t *testing.T) {
	t.Parallel()
	tick1 := readTestdata(t, "testdata/runner_tick1.json")
	trade1 := readTestdata(t, "testdata/orders_trade.html")
	trade2 := readTestdata(t, "testdata/orders_trade_next.html")
	ordersOnly := []byte(`{"objects":[{"type":"orders_counters","tag":"oc2","data":{"buyer":0,"seller":2}}]}`)
	chatsOnly := []byte(`{"objects":[{"type":"chat_bookmarks","tag":"bm2","data":{"html":"<div class=\"contact-list\"><a class=\"contact-item\" data-id=\"10\" data-node-msg=\"101\" data-user-msg=\"1\"><div class=\"media-user-name\">Alice</div><div class=\"contact-item-message\">next</div></a></div>"}}]}`)
	var posts atomic.Int32
	var sales atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/runner/":
			body, _ := io.ReadAll(r.Body)
			form, err := url.ParseQuery(string(body))
			if err != nil {
				t.Errorf("form %v", err)
			}
			objects := form.Get("objects")
			n := posts.Add(1)
			switch n {
			case 1:
				_, _ = w.Write(tick1)
			case 2:
				if !strings.Contains(objects, "bm1") || !strings.Contains(objects, "oc1") {
					t.Errorf("second tags %s", objects)
				}
				_, _ = w.Write(ordersOnly)
			case 3:
				if !strings.Contains(objects, "bm1") || !strings.Contains(objects, "oc2") {
					t.Errorf("third tags %s", objects)
				}
				_, _ = w.Write(chatsOnly)
			default:
				if !strings.Contains(objects, "bm2") || !strings.Contains(objects, "oc2") {
					t.Errorf("later tags %s", objects)
				}
				_, _ = w.Write([]byte(`{"objects":[]}`))
			}
		case "/orders/trade":
			if sales.Add(1) == 1 {
				_, _ = w.Write(trade1)
				return
			}
			_, _ = w.Write(trade2)
		default:
			t.Errorf("path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	runner := NewRunner(c)

	if _, err := runner.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	events, err := runner.Poll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Kind != EventNewOrder || events[0].Order == nil || events[0].Order.ID != "NEWID" {
		t.Fatalf("orders %#v", events)
	}
	events, err = runner.Poll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Kind != EventNewMessage || events[0].Message == nil || events[0].Message.Text != "next" {
		t.Fatalf("chats %#v", events)
	}
	if sales.Load() != 3 {
		t.Fatalf("sales %d", sales.Load())
	}
	if _, err := runner.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
}
