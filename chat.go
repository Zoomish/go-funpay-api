package funpay

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

// SentMessage — отправленное сообщение, текст или картинка.
type SentMessage struct {
	ID     int64
	ChatID int64
	Text   string
}

// SendMessage отправляет текст в чат и не повторяет запрос.
// chatID <= 0 или пустой текст — [ErrArgument]. Пустая сессия — [ErrSession]. Слишком часто — [ErrMessageFlood]. Иной отказ — [APIError]. Нет принятого ответа — [ErrParse].
// Принятый ответ без id оставляет [SentMessage.ID] равным 0. Если runner не nil, ненулевой id запоминается как исходящий.
func (c *Client) SendMessage(ctx context.Context, chatID int64, text string, runner *Runner) (SentMessage, error) {
	if chatID <= 0 {
		return SentMessage{}, fmt.Errorf("%w: chat id", ErrArgument)
	}
	return c.SendNodeMessage(ctx, strconv.FormatInt(chatID, 10), text, runner)
}

// SendNodeMessage отправляет текст в чат по числовому id или имени узла users-X-Y.
// Пустой узел, узел не из этих двух видов или пустой текст — [ErrArgument]. Пустая сессия — [ErrSession].
// Слишком часто — [ErrMessageFlood]. Иной отказ — [APIError]. Нет принятого ответа — [ErrParse]. Запрос не повторяется.
func (c *Client) SendNodeMessage(ctx context.Context, node, text string, runner *Runner) (SentMessage, error) {
	text = strings.TrimSpace(text)
	node = strings.TrimSpace(node)
	chatID, err := parseChatNode(node)
	if err != nil {
		return SentMessage{}, err
	}
	if text == "" {
		return SentMessage{}, fmt.Errorf("%w: text", ErrArgument)
	}
	csrf, userID := c.session()
	if csrf == "" || userID <= 0 {
		return SentMessage{}, ErrSession
	}
	status, body, err := c.postMessage(ctx, csrf, userID, nodeValue(node, chatID), text, 0)
	if err != nil {
		return SentMessage{}, err
	}
	return c.sentNodeMessage(status, body, chatID, node, text, runner)
}

// SendOrderMessage пишет в чат заказа. Сначала читает [Order.NodeName], затем шлёт текст.
// Пустой id и id с /, ? или # — [ErrArgument]. Ведущий # снимается. POST сообщения не повторяется.
func (c *Client) SendOrderMessage(ctx context.Context, orderID, text string, runner *Runner) (SentMessage, error) {
	id := strings.TrimPrefix(strings.TrimSpace(orderID), "#")
	if id == "" || strings.ContainsAny(id, "/?#") {
		return SentMessage{}, fmt.Errorf("%w: order id", ErrArgument)
	}
	order, err := c.Order(ctx, id)
	if err != nil {
		return SentMessage{}, err
	}
	if strings.TrimSpace(order.NodeName) == "" {
		return SentMessage{}, fmt.Errorf("%w: chat node", ErrParse)
	}
	return c.SendNodeMessage(ctx, order.NodeName, text, runner)
}

func (c *Client) sentMessage(status int, body []byte, chatID int64, fallback string, runner *Runner) (SentMessage, error) {
	return c.sentNodeMessage(status, body, chatID, "", fallback, runner)
}

func (c *Client) sentNodeMessage(status int, body []byte, chatID int64, nodeName, fallback string, runner *Runner) (SentMessage, error) {
	sent, err := parse.ParseSentNode(body, chatID, nodeName)
	if err != nil {
		return SentMessage{}, c.parseErr(err)
	}
	if sent.ResponseError != "" {
		if messageFlood(sent.ResponseError) {
			return SentMessage{}, ErrMessageFlood
		}
		return SentMessage{}, &APIError{Status: status, Message: redact(c.goldenKey, sent.ResponseError)}
	}
	if !sent.Accepted {
		return SentMessage{}, fmt.Errorf("%w: message", ErrParse)
	}
	text := sent.Text
	if text == "" {
		text = fallback
	}
	if chatID <= 0 {
		chatID = sent.ChatID
	}
	if sent.ID > 0 && runner != nil && chatID > 0 {
		runner.RememberOutgoing(chatID, sent.ID)
	}
	return SentMessage{ID: sent.ID, ChatID: chatID, Text: text}, nil
}

func (c *Client) postMessage(ctx context.Context, csrf string, userID int64, node any, text string, imageID int64) (int, []byte, error) {
	objects, err := runnerObjects(userID, "", "")
	if err != nil {
		return 0, nil, err
	}
	data := map[string]any{
		"node":         node,
		"last_message": -1,
		"content":      text,
	}
	if imageID > 0 {
		data["image_id"] = imageID
		data["content"] = ""
	}
	payload, err := json.Marshal(map[string]any{
		"action": "chat_message",
		"data":   data,
	})
	if err != nil {
		return 0, nil, fmt.Errorf("funpay: message: %w", err)
	}
	form := url.Values{}
	form.Set("csrf_token", csrf)
	form.Set("objects", string(objects))
	form.Set("request", string(payload))
	header := make(http.Header)
	header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	header.Set("X-Requested-With", "XMLHttpRequest")
	status, _, body, _, err := c.do(ctx, request{
		method:     http.MethodPost,
		path:       "/runner/",
		header:     header,
		body:       []byte(form.Encode()),
		idempotent: false,
	})
	return status, body, err
}

func parseChatNode(node string) (int64, error) {
	if node == "" {
		return 0, fmt.Errorf("%w: chat id", ErrArgument)
	}
	if id, err := strconv.ParseInt(node, 10, 64); err == nil {
		if id <= 0 {
			return 0, fmt.Errorf("%w: chat id", ErrArgument)
		}
		return id, nil
	}
	if !chatNodeName(node) {
		return 0, fmt.Errorf("%w: chat id", ErrArgument)
	}
	return 0, nil
}

func chatNodeName(node string) bool {
	if !strings.HasPrefix(node, "users-") {
		return false
	}
	rest := strings.TrimPrefix(node, "users-")
	left, right, ok := strings.Cut(rest, "-")
	if !ok || left == "" || right == "" || strings.Contains(right, "-") {
		return false
	}
	return chatDigits(left) && chatDigits(right)
}

func chatDigits(raw string) bool {
	if raw == "" || raw[0] == '0' {
		return false
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return false
		}
	}
	return true
}

func nodeValue(node string, chatID int64) any {
	if chatID > 0 {
		return chatID
	}
	return node
}

func messageFlood(text string) bool {
	switch text {
	case "Нельзя отправлять сообщения слишком часто.",
		"You cannot send messages too frequently.",
		"Не можна надсилати повідомлення занадто часто.",
		"Нельзя слишком часто отправлять сообщения разным пользователям.",
		"Не можна надто часто надсилати повідомлення різним користувачам.",
		"You cannot message multiple users too frequently.":
		return true
	default:
		return false
	}
}
