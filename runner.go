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
// Цикл и пауза между тиками живут у вызывающего. Параллельный Poll одного Runner нельзя.
type Runner struct {
	client *Client

	mu       sync.Mutex
	busy     bool
	ready    bool
	chatTag  string
	orderTag string
	orders   map[string]struct{}
	bought   map[string]struct{}
	chats    map[int64]int64
	outgoing map[int64]map[int64]struct{}

	purchases     bool
	purchasesSeen bool
}

// NewRunner возвращает [Runner] для одного [Client].
// Пока снимка нет, успешный Poll с данными только запоминает его.
func NewRunner(c *Client) *Runner {
	return &Runner{
		client:   c,
		orders:   map[string]struct{}{},
		bought:   map[string]struct{}{},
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

// WatchPurchases включает чтение покупок в следующий Poll.
// Пока флаг выключен, Poll смотрит только продажи.
func (r *Runner) WatchPurchases(on bool) {
	r.mu.Lock()
	r.purchases = on
	r.mu.Unlock()
}

// Poll возвращает, что появилось с прошлого успешного тика.
// Пока снимка нет, ответ с данными только записывает его. Пустой ответ не меняет снимок и отдаёт nil, nil.
// Если пришёл только один из объектов чатов или заказов, снимок второй стороны не меняется.
// Последовательные вызовы разрешены. Параллельный Poll — [ErrPollBusy].
// Покупки читаются, только если включён [Runner.WatchPurchases].
// Пустая сессия — [ErrSession].
func (r *Runner) Poll(ctx context.Context) ([]Event, error) {
	csrf, userID := r.client.session()
	if csrf == "" || userID <= 0 {
		return nil, ErrSession
	}
	r.mu.Lock()
	if r.busy {
		r.mu.Unlock()
		return nil, ErrPollBusy
	}
	r.busy = true
	watch := r.purchases
	chatTag, orderTag := r.chatTag, r.orderTag
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		r.busy = false
		r.mu.Unlock()
	}()

	runnerBody, err := r.postRunner(ctx, chatTag, orderTag)
	if err != nil {
		return nil, err
	}
	html, nextChat, nextOrder, sawHTML, sawCounter, err := parseRunner(runnerBody)
	if errors.Is(err, errRunnerQuiet) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var bookmarks []parse.Bookmark
	if sawHTML {
		bookmarks, err = parse.ParseBookmarks([]byte(html))
		if err != nil {
			return nil, r.client.parseErr(err)
		}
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
	var bought []parse.TradeOrder
	if watch {
		_, _, buyBody, _, err := r.client.do(ctx, request{
			method:     http.MethodGet,
			path:       "/orders/",
			idempotent: true,
		})
		if err != nil {
			return nil, err
		}
		bought, _, err = parse.ParseTrade(buyBody)
		if err != nil {
			return nil, r.client.parseErr(err)
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	return r.commit(bookmarks, orders, bought, watch, nextChat, nextOrder, sawHTML, sawCounter), nil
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

func (r *Runner) commit(chats []parse.Bookmark, orders, bought []parse.TradeOrder, watch bool, chatTag, orderTag string, sawHTML, sawCounter bool) []Event {
	var purchases []Event
	if watch {
		purchases = r.purchaseEvents(bought)
	}
	if !sawHTML {
		chatTag = r.chatTag
		chats = bookmarksFromSnapshot(r.chats)
	}
	if !sawCounter {
		orderTag = r.orderTag
	}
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
	events = append(events, purchases...)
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

func (r *Runner) purchaseEvents(orders []parse.TradeOrder) []Event {
	if !r.purchasesSeen {
		r.rememberBuys(orders)
		return nil
	}
	next := make(map[string]struct{}, len(orders))
	var events []Event
	for _, order := range orders {
		next[order.ID] = struct{}{}
		if _, seen := r.bought[order.ID]; seen {
			continue
		}
		card := OrderCard{
			ID:       order.ID,
			User:     order.User,
			Status:   order.Status,
			Price:    Money{Minor: order.Price.Minor, Currency: order.Price.Currency},
			HasPrice: order.HasPrice,
		}
		events = append(events, Event{Kind: EventNewOrder, Order: &card, Purchase: true})
	}
	r.bought = next
	return events
}

func (r *Runner) rememberBuys(orders []parse.TradeOrder) {
	next := make(map[string]struct{}, len(orders))
	for _, order := range orders {
		next[order.ID] = struct{}{}
	}
	r.bought = next
	r.purchasesSeen = true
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

func parseRunner(body []byte) (string, string, string, bool, bool, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil || len(top["objects"]) == 0 || string(top["objects"]) == "null" {
		return "", "", "", false, false, fmt.Errorf("%w: runner", ErrParse)
	}
	if bytes.Equal(bytes.TrimSpace(top["objects"]), []byte("[]")) {
		return "", "", "", false, false, errRunnerQuiet
	}
	var doc struct {
		Objects []struct {
			Type string          `json:"type"`
			Tag  string          `json:"tag"`
			Data json.RawMessage `json:"data"`
		} `json:"objects"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return "", "", "", false, false, fmt.Errorf("%w: runner", ErrParse)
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
				return "", "", "", false, false, fmt.Errorf("%w: bookmarks", ErrParse)
			}
			html = *data.HTML
			chatTag = obj.Tag
			sawHTML = true
		case "orders_counters":
			orderTag = obj.Tag
			sawCounter = true
		}
	}
	if !sawHTML && !sawCounter {
		return "", "", "", false, false, fmt.Errorf("%w: objects", ErrParse)
	}
	return html, chatTag, orderTag, sawHTML, sawCounter, nil
}

func bookmarksFromSnapshot(chats map[int64]int64) []parse.Bookmark {
	out := make([]parse.Bookmark, 0, len(chats))
	for id, msgID := range chats {
		out = append(out, parse.Bookmark{ID: id, MessageID: msgID})
	}
	return out
}
