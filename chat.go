package funpay

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

// SentMessage — отправленное текстовое сообщение.
type SentMessage struct {
	ID     int64
	ChatID int64
	Text   string
}

// SendMessage отправляет текст в чат. Запрос не повторяется.
// runner, если не nil и в ответе есть id сообщения, вызывает RememberOutgoing и не подставляет tag текущего Poll.
// Id сообщения берётся из data-node-msg закладки в том же ответе. Узла chat_node там нет.
// Если нет и закладки, а текст принят, [SentMessage.ID] равен 0 и следующий Poll может показать его как входящее.
// ErrParse значит, что приёма нет и текст в ответе не найден.
// До отправки пустой текст и неположительный chatID — [ErrArgument], пустая сессия — [ErrSession].
func (c *Client) SendMessage(ctx context.Context, chatID int64, text string, runner *Runner) (SentMessage, error) {
	text = strings.TrimSpace(text)
	if chatID <= 0 || text == "" {
		return SentMessage{}, fmt.Errorf("%w: message", ErrArgument)
	}
	csrf, userID := c.session()
	if csrf == "" || userID <= 0 {
		return SentMessage{}, ErrSession
	}
	status, body, err := c.postMessage(ctx, csrf, userID, chatID, text)
	if err != nil {
		return SentMessage{}, err
	}
	sent, err := parse.ParseSent(body, chatID)
	if err != nil {
		return SentMessage{}, fmt.Errorf("%w: %v", ErrParse, err)
	}
	if sent.ResponseError != "" {
		if messageFlood(sent.ResponseError) {
			return SentMessage{}, ErrMessageFlood
		}
		return SentMessage{}, &APIError{Status: status, Message: redact(c.goldenKey, sent.ResponseError)}
	}
	if sent.HasNode && sent.ID > 0 && sent.HasText {
		if runner != nil {
			runner.RememberOutgoing(chatID, sent.ID)
		}
		return SentMessage{ID: sent.ID, ChatID: chatID, Text: sent.Text}, nil
	}
	if sent.Accepted && !sent.HasNode {
		return SentMessage{ChatID: chatID, Text: text}, nil
	}
	return SentMessage{}, fmt.Errorf("%w: message", ErrParse)
}

func (c *Client) postMessage(ctx context.Context, csrf string, userID, chatID int64, text string) (int, []byte, error) {
	objects, err := runnerObjects(userID, "", "")
	if err != nil {
		return 0, nil, err
	}
	payload, err := json.Marshal(map[string]any{
		"action": "chat_message",
		"data": map[string]any{
			"node":         chatID,
			"last_message": -1,
			"content":      text,
		},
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
