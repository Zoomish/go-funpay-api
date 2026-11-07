package funpay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

var errRunnerQuiet = errors.New("funpay: runner quiet")

// Runner опрашивает новые заказы и сообщения одним тиком.
// Цикл и пауза между тиками живут у вызывающего. На один Runner приходится один Poll.
type Runner struct {
	client *Client

	mu       sync.Mutex
	ready    bool
	chatTag  string
	orderTag string
	orders   map[string]struct{}
	chats    map[int64]int64
	outgoing map[int64]map[int64]struct{}
}

// NewRunner не ходит в сеть.
func NewRunner(c *Client) *Runner {
	return &Runner{
		client:   c,
		orders:   map[string]struct{}{},
		chats:    map[int64]int64{},
		outgoing: map[int64]map[int64]struct{}{},
	}
}

// RememberOutgoing помечает своё сообщение, чтобы следующий Poll не отдал его как входящее.
func (r *Runner) RememberOutgoing(chatID, messageID int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.remember(chatID, messageID)
}

func (r *Runner) remember(chatID, messageID int64) {
	set := r.outgoing[chatID]
	if set == nil {
		set = map[int64]struct{}{}
		r.outgoing[chatID] = set
	}
	set[messageID] = struct{}{}
}

// Poll делает POST /runner/. Если objects не пустой, ещё GET /orders/trade.
// Пустой objects возвращает nil без GET и не меняет снимок.
// Первый успешный тик запоминает снимок и возвращает nil.
// Новый заказ — это id, которого не было на прошлой первой странице; смена статуса того же id молчит.
// Id, ушедший со страницы и вернувшийся, снова новый.
// Новое сообщение — последняя реплика закладки с большим data-node-msg и непустым текстом.
// Пустой текст событие не даёт, но сдвигает запомненный id.
// Чат, которого нет в этом ответе, остаётся в снимке: тот же id молчит.
// RememberOutgoing можно звать рядом с единственным Poll. Второй Poll нельзя: мьютекс не покрывает оба HTTP-запроса.
func (r *Runner) Poll(ctx context.Context) ([]Event, error) {
	csrf, userID := r.client.session()
	if csrf == "" || userID <= 0 {
		return nil, ErrSession
	}
	r.mu.Lock()
	chatTag, orderTag := r.chatTag, r.orderTag
	r.mu.Unlock()

	runnerBody, err := r.postRunner(ctx, chatTag, orderTag)
	if err != nil {
		return nil, err
	}
	html, nextChat, nextOrder, err := parseRunner(runnerBody)
	if errors.Is(err, errRunnerQuiet) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	bookmarks, err := parse.ParseBookmarks([]byte(html))
	if err != nil {
		return nil, r.client.parseErr(err)
	}
	_, _, tradeBody, _, err := r.client.do(ctx, request{
		method:     http.MethodGet,
		path:       "/orders/trade",
		idempotent: true,
	})
	if err != nil {
		return nil, err
	}
	orders, _, err := parse.ParseTrade(tradeBody)
	if err != nil {
		return nil, r.client.parseErr(err)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	return r.commit(bookmarks, orders, nextChat, nextOrder), nil
}

func (r *Runner) postRunner(ctx context.Context, chatTag, orderTag string) ([]byte, error) {
	header := make(http.Header)
	header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	header.Set("X-Requested-With", "XMLHttpRequest")
	for attempt := 0; attempt < 2; attempt++ {
		csrf, userID := r.client.session()
		if csrf == "" || userID <= 0 {
			return nil, ErrSession
		}
		objects, err := runnerObjects(userID, chatTag, orderTag)
		if err != nil {
			return nil, err
		}
		form := url.Values{}
		form.Set("csrf_token", csrf)
		form.Set("objects", string(objects))
		form.Set("request", "false")
		_, _, body, _, err := r.client.do(ctx, request{
			method:             http.MethodPost,
			path:               "/runner/",
			header:             header,
			body:               []byte(form.Encode()),
			idempotent:         true,
			skipSessionRefresh: true,
		})
		if errors.Is(err, ErrUnauthenticated) && attempt == 0 {
			if err = r.client.Refresh(ctx); err != nil {
				return nil, err
			}
			continue
		}
		return body, err
	}
	return nil, ErrUnauthenticated
}

func runnerObjects(userID int64, chatTag, orderTag string) ([]byte, error) {
	objects, err := json.Marshal([]map[string]any{
		{"type": "chat_bookmarks", "id": userID, "tag": chatTag, "data": false},
		{"type": "orders_counters", "id": userID, "tag": orderTag, "data": false},
	})
	if err != nil {
		return nil, fmt.Errorf("funpay: runner objects: %w", err)
	}
	return objects, nil
}

func (r *Runner) commit(chats []parse.Bookmark, orders []parse.TradeOrder, chatTag, orderTag string) []Event {
	if !r.ready {
		r.store(chats, orders, chatTag, orderTag)
		return nil
	}
	var events []Event
	nextOrders := make(map[string]struct{}, len(orders))
	for _, order := range orders {
		nextOrders[order.ID] = struct{}{}
		if _, seen := r.orders[order.ID]; seen {
			continue
		}
		card := OrderCard{
			ID:       order.ID,
			User:     order.User,
			Status:   order.Status,
			Price:    Money{Minor: order.Price.Minor, Currency: order.Price.Currency},
			HasPrice: order.HasPrice,
		}
		events = append(events, Event{Kind: EventNewOrder, Order: &card})
	}
	nextChats := make(map[int64]int64, len(chats))
	for _, chat := range chats {
		prev, seen := r.chats[chat.ID]
		if !seen {
			prev = -1
		}
		nextChats[chat.ID] = chat.MessageID
		if !chat.HasText || chat.MessageID <= prev {
			continue
		}
		if _, own := r.outgoing[chat.ID][chat.MessageID]; own {
			continue
		}
		note := ChatNote{
			ChatID:    chat.ID,
			MessageID: chat.MessageID,
			Author:    chat.Author,
			Text:      chat.Text,
		}
		events = append(events, Event{Kind: EventNewMessage, Message: &note})
	}
	for id, msgID := range r.chats {
		if _, seen := nextChats[id]; !seen {
			nextChats[id] = msgID
		}
	}
	r.orders = nextOrders
	r.chats = nextChats
	r.chatTag = chatTag
	r.orderTag = orderTag
	r.pruneOutgoing()
	return events
}

func (r *Runner) store(chats []parse.Bookmark, orders []parse.TradeOrder, chatTag, orderTag string) {
	nextOrders := make(map[string]struct{}, len(orders))
	for _, order := range orders {
		nextOrders[order.ID] = struct{}{}
	}
	nextChats := make(map[int64]int64, len(chats))
	for _, chat := range chats {
		nextChats[chat.ID] = chat.MessageID
	}
	r.orders = nextOrders
	r.chats = nextChats
	r.chatTag = chatTag
	r.orderTag = orderTag
	r.ready = true
	r.pruneOutgoing()
}

func (r *Runner) pruneOutgoing() {
	for chatID, ids := range r.outgoing {
		msgID, ok := r.chats[chatID]
		if !ok {
			continue
		}
		for id := range ids {
			if id <= msgID {
				delete(ids, id)
			}
		}
		if len(ids) == 0 {
			delete(r.outgoing, chatID)
		}
	}
}

func parseRunner(body []byte) (string, string, string, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil || len(top["objects"]) == 0 || string(top["objects"]) == "null" {
		return "", "", "", fmt.Errorf("%w: runner", ErrParse)
	}
	if bytes.Equal(bytes.TrimSpace(top["objects"]), []byte("[]")) {
		return "", "", "", errRunnerQuiet
	}
	var doc struct {
		Objects []struct {
			Type string          `json:"type"`
			Tag  string          `json:"tag"`
			Data json.RawMessage `json:"data"`
		} `json:"objects"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return "", "", "", fmt.Errorf("%w: runner", ErrParse)
	}
	var (
		html       string
		chatTag    string
		orderTag   string
		sawHTML    bool
		sawCounter bool
	)
	for _, obj := range doc.Objects {
		switch obj.Type {
		case "chat_bookmarks":
			var data struct {
				HTML *string `json:"html"`
			}
			if len(obj.Data) == 0 || string(obj.Data) == "null" || json.Unmarshal(obj.Data, &data) != nil || data.HTML == nil {
				return "", "", "", fmt.Errorf("%w: bookmarks", ErrParse)
			}
			html = *data.HTML
			chatTag = obj.Tag
			sawHTML = true
		case "orders_counters":
			orderTag = obj.Tag
			sawCounter = true
		}
	}
	if !sawHTML || !sawCounter {
		return "", "", "", fmt.Errorf("%w: objects", ErrParse)
	}
	return html, chatTag, orderTag, nil
}
