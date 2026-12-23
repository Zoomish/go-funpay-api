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
	"sync/atomic"
	"testing"
)

func TestSendMessage(t *testing.T) {
	t.Parallel()
	okBody := readTestdata(t, "testdata/send_message_ok.json")
	var sends atomic.Int32
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "orders/trade") {
			_, _ = io.WriteString(w, `<div class="dyn-table"></div>`)
			return
		}
		if r.URL.Path != "/runner/" {
			t.Errorf("path %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		form, err := url.ParseQuery(string(body))
		if err != nil {
			t.Errorf("form %v", err)
		}
		if form.Get("request") == "false" {
			n := polls.Add(1)
			msgID := int64(50)
			text := "old"
			if n > 1 {
				msgID = 55
				text = "hello there"
			}
			_, _ = w.Write(runnerPage(10, msgID, text))
			return
		}
		sends.Add(1)
		if r.Header.Get("X-Requested-With") != "XMLHttpRequest" {
			t.Errorf("xhr %q", r.Header.Get("X-Requested-With"))
		}
		if form.Get("csrf_token") != "csrf-test" {
			t.Errorf("csrf %q", form.Get("csrf_token"))
		}
		if len(form) != 3 {
			t.Errorf("fields %v", form)
		}
		var req struct {
			Action string `json:"action"`
			Data   struct {
				Node    int64  `json:"node"`
				Last    int    `json:"last_message"`
				Content string `json:"content"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(form.Get("request")), &req); err != nil {
			t.Errorf("request %v", err)
		}
		if req.Action != "chat_message" || req.Data.Node != 10 || req.Data.Last != -1 || req.Data.Content != "hello there" {
			t.Errorf("request %#v", req)
		}
		if strings.Contains(req.Data.Content, "\u2063") || len(req.Data.Content) != len("hello there") {
			t.Errorf("content %q", req.Data.Content)
		}
		_, _ = w.Write(okBody)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{Locale: LocaleEN})
	c.setSession("csrf-test", 42)
	runner := NewRunner(c)
	if events, err := runner.Poll(context.Background()); err != nil || events != nil {
		t.Fatalf("base %v %#v", err, events)
	}
	got, err := c.SendMessage(context.Background(), 10, "  hello there  ", runner)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != 55 || got.ChatID != 10 || got.Text != "hello there" {
		t.Fatalf("%#v", got)
	}
	if sends.Load() != 1 {
		t.Fatalf("sends %d", sends.Load())
	}
	events, err := runner.Poll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("%#v", events)
	}
}

func TestSendMessageNilRunner(t *testing.T) {
	t.Parallel()
	body := readTestdata(t, "testdata/send_message_ok.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	got, err := c.SendMessage(context.Background(), 10, "hello there", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != 55 {
		t.Fatalf("%#v", got)
	}
}

func TestSendMessageFlood(t *testing.T) {
	t.Parallel()
	phrases := []string{
		"Нельзя отправлять сообщения слишком часто.",
		"You cannot send messages too frequently.",
		"Не можна надсилати повідомлення занадто часто.",
		"Нельзя слишком часто отправлять сообщения разным пользователям.",
		"Не можна надто часто надсилати повідомлення різним користувачам.",
		"You cannot message multiple users too frequently.",
	}
	for _, phrase := range phrases {
		t.Run(phrase, func(t *testing.T) {
			t.Parallel()
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				raw, _ := json.Marshal(map[string]any{"response": map[string]any{"error": phrase}})
				_, _ = w.Write(raw)
			}))
			t.Cleanup(srv.Close)
			c := testClient(t, srv, Options{})
			c.setSession("csrf-test", 42)
			_, err := c.SendMessage(context.Background(), 10, "hi", nil)
			if !errors.Is(err, ErrMessageFlood) {
				t.Fatalf("got %v", err)
			}
			if hits.Load() != 1 {
				t.Fatalf("hits %d", hits.Load())
			}
		})
	}
}

func TestSendMessageAPIError(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = io.WriteString(w, `{"response":{"error":"нельзя"}}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	_, err := c.SendMessage(context.Background(), 10, "hi", nil)
	var api *APIError
	if !errors.As(err, &api) || api.Message != "нельзя" {
		t.Fatalf("got %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits %d", hits.Load())
	}
}

func TestSendMessageHidesGoldenKey(t *testing.T) {
	t.Parallel()
	const key = "super-secret-key"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := json.Marshal(map[string]any{"response": map[string]any{"error": "leak " + key}})
		_, _ = w.Write(raw)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{GoldenKey: key})
	c.setSession("csrf-test", 42)
	_, err := c.SendMessage(context.Background(), 10, "hi", nil)
	if err == nil || strings.Contains(err.Error(), key) {
		t.Fatalf("got %v", err)
	}
}

func TestSendMessageLoginOnce(t *testing.T) {
	t.Parallel()
	var posts atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("POST /runner/", func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		http.Redirect(w, r, "/account/login", http.StatusFound)
	})
	mux.HandleFunc("GET /account/login", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	_, err := c.SendMessage(context.Background(), 10, "hi", nil)
	if !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("got %v", err)
	}
	if posts.Load() != 1 {
		t.Fatalf("posts %d", posts.Load())
	}
}

func TestSendMessageRateLimitOnce(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	sl := &recordSleep{}
	c.sleep = sl
	_, err := c.SendMessage(context.Background(), 10, "hi", nil)
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("got %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits %d", hits.Load())
	}
	if d := sl.durations(); len(d) != 0 {
		t.Fatalf("sleeps %v", d)
	}
}

func TestSendMessageRejectsEmpty(t *testing.T) {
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
	if _, err = c.SendMessage(context.Background(), 0, "hi", nil); err == nil {
		t.Fatal("chat id")
	}
	if _, err = c.SendMessage(context.Background(), 10, "  ", nil); err == nil {
		t.Fatal("text")
	}
	c.setSession("csrf-test", 42)
	if _, err = c.SendMessage(context.Background(), 10, "hi", nil); !errors.Is(err, ErrSession) && hits.Load() == 0 {
		t.Fatal("expected a request or session")
	}
	fresh, err := New(Options{GoldenKey: "k", UserAgent: "ua", HTTPClient: hc})
	if err != nil {
		t.Fatal(err)
	}
	hits.Store(0)
	if _, err = fresh.SendMessage(context.Background(), 10, "hi", nil); !errors.Is(err, ErrSession) {
		t.Fatalf("got %v", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("hits %d", hits.Load())
	}
}

func TestSendMessageWithoutTextNode(t *testing.T) {
	t.Parallel()
	const bad = `{"response":{},"objects":[{"type":"chat_node","data":{"node":{"id":10},"messages":[{"id":99,"html":"<div class=\"other\">x</div>"}]}},{"type":"chat_bookmarks","data":{"html":"<div class=\"contact-list\"><a class=\"contact-item\" data-id=\"10\" data-node-msg=\"77\"></a></div>"}}]}`
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "orders/trade") {
			_, _ = io.WriteString(w, `<div class="dyn-table"></div>`)
			return
		}
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		if form.Get("request") == "false" {
			n := polls.Add(1)
			msgID := int64(50)
			text := "old"
			if n > 1 {
				msgID = 77
				text = "x"
			}
			_, _ = w.Write(runnerPage(10, msgID, text))
			return
		}
		_, _ = io.WriteString(w, bad)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	runner := NewRunner(c)
	if _, err := runner.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	sent, err := c.SendMessage(context.Background(), 10, "x", runner)
	if err != nil {
		t.Fatal(err)
	}
	if sent.ID != 77 {
		t.Fatalf("%#v", sent)
	}
	events, err := runner.Poll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("%#v", events)
	}
}

func TestSendMessageAcceptedWithoutNode(t *testing.T) {
	t.Parallel()
	pages := []string{
		`{"response":{}}`,
		`{"response":{"error":false},"objects":[]}`,
	}
	for _, page := range pages {
		t.Run(page, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, page)
			}))
			t.Cleanup(srv.Close)
			c := testClient(t, srv, Options{})
			c.setSession("csrf-test", 42)
			sent, err := c.SendMessage(context.Background(), 10, "Sorry, no.", nil)
			if err != nil {
				t.Fatal(err)
			}
			if sent.ID != 0 || sent.ChatID != 10 || sent.Text != "Sorry, no." {
				t.Fatalf("%#v", sent)
			}
		})
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"objects":[]}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	if _, err := c.SendMessage(context.Background(), 10, "Sorry, no.", nil); !errors.Is(err, ErrParse) {
		t.Fatalf("got %v", err)
	}
}

func TestSendMessageIDFromBookmark(t *testing.T) {
	t.Parallel()
	const page = `{"response":{"error":null},"objects":[{"type":"chat_bookmarks","data":{"html":"<div class=\"contact-list\"><a class=\"contact-item\" data-id=\"10\" data-node-msg=\"77\"><div class=\"media-user-name\">Bob</div><div class=\"contact-item-message\">not interested, sorry</div></a></div>"}},{"type":"orders_counters","data":{"buyer":0,"seller":0}}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	sent, err := c.SendMessage(context.Background(), 10, "not interested, sorry", nil)
	if err != nil {
		t.Fatal(err)
	}
	if sent.ID != 77 || sent.ChatID != 10 || sent.Text != "not interested, sorry" {
		t.Fatalf("%#v", sent)
	}
}

func TestSendNodeMessageUsersNode(t *testing.T) {
	t.Parallel()
	okBody := `{"response":{},"objects":[{"type":"chat_node","data":{"node":{"id":10,"name":"users-5-9"},"messages":[{"id":99,"html":"<div class=\"chat-msg-text\">hello there</div>"}]}}]}`
	var node any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		form, err := url.ParseQuery(string(body))
		if err != nil {
			t.Errorf("form %v", err)
		}
		var req struct {
			Data struct {
				Node any `json:"node"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(form.Get("request")), &req); err != nil {
			t.Errorf("request %v", err)
		}
		node = req.Data.Node
		_, _ = io.WriteString(w, okBody)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	got, err := c.SendNodeMessage(context.Background(), "users-5-9", "hello there", nil)
	if err != nil {
		t.Fatal(err)
	}
	if node != "users-5-9" {
		t.Fatalf("node %#v", node)
	}
	if got.ChatID != 10 || got.Text != "hello there" {
		t.Fatalf("%#v", got)
	}
	if _, err := c.SendNodeMessage(context.Background(), "chat-1", "hello there", nil); !errors.Is(err, ErrArgument) {
		t.Fatalf("got %v", err)
	}
}

func TestSendOrderMessage(t *testing.T) {
	t.Parallel()
	const orderPage = `{"status":"SUCCESS","data":{"STAR50":{"order_uid":"STAR50","game":{"game_id":224},"section":{"local_id":2418},"buyer":{"user_id":5,"name":"buyer"},"seller":{"user_id":9,"name":"seller"},"currency":"USD","amount":"1.09","status":"paid","chat":{"node_name":"users-5-9"},"type_data":{"amount":"1","player":"durov"}}}}`
	okBody := `{"response":{},"objects":[{"type":"chat_node","data":{"node":{"id":10,"name":"users-5-9"},"messages":[{"id":99,"html":"<div class=\"chat-msg-text\">Stars sent</div>"}]}}]}`
	var sends atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/orders/get" {
			_, _ = io.WriteString(w, orderPage)
			return
		}
		if r.URL.Path != "/runner/" {
			t.Errorf("path %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		sends.Add(1)
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		if !strings.Contains(form.Get("request"), `"node":"users-5-9"`) {
			t.Errorf("request %s", form.Get("request"))
		}
		_, _ = io.WriteString(w, okBody)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	got, err := c.SendOrderMessage(context.Background(), "#STAR50", "Stars sent", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.ChatID != 10 || got.Text != "Stars sent" || sends.Load() != 1 {
		t.Fatalf("%#v sends %d", got, sends.Load())
	}
}

func runnerPage(chatID, msgID int64, text string) []byte {
	html := fmt.Sprintf(`<div class="contact-list"><a class="contact-item" data-id="%d" data-node-msg="%d" data-user-msg="1"><div class="media-user-name">Alice</div><div class="contact-item-message">%s</div></a></div>`, chatID, msgID, text)
	raw, _ := json.Marshal(map[string]any{
		"objects": []any{
			map[string]any{"type": "chat_bookmarks", "tag": "t", "data": map[string]any{"html": html}},
			map[string]any{"type": "orders_counters", "tag": "o", "data": map[string]any{"seller": 1}},
		},
	})
	return raw
}
