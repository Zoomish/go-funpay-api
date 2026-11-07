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

// SentMessage — отправленное сообщение, текст или картинка.
type SentMessage struct {
	ID     int64
	ChatID int64
	Text   string
}

// SendMessage отправляет текст в чат. Запрос не повторяется.
// Id — data-node-msg закладки этого чата в принятом ответе. Текст закладки для id не нужен.
// Принятый ответ без такого id оставляет [SentMessage.ID] равным 0.
// Нет принятого response — [ErrParse].
// runner, если не nil и id ненулевой, вызывает RememberOutgoing.
// chatID <= 0 — [ErrArgument] с хвостом «chat id». Пустой текст — хвост «text». Пустая сессия — [ErrSession].
func (c *Client) SendMessage(ctx context.Context, chatID int64, text string, runner *Runner) (SentMessage, error) {
	text = strings.TrimSpace(text)
	if chatID <= 0 {
		return SentMessage{}, fmt.Errorf("%w: chat id", ErrArgument)
	}
	if text == "" {
		return SentMessage{}, fmt.Errorf("%w: text", ErrArgument)
	}
	csrf, userID := c.session()
	if csrf == "" || userID <= 0 {
		return SentMessage{}, ErrSession
	}
	status, body, err := c.postMessage(ctx, csrf, userID, chatID, text, 0)
	if err != nil {
		return SentMessage{}, err
	}
	return c.sentMessage(status, body, chatID, text, runner)
}

func (c *Client) sentMessage(status int, body []byte, chatID int64, fallback string, runner *Runner) (SentMessage, error) {
	sent, err := parse.ParseSent(body, chatID)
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
	if sent.ID > 0 && runner != nil {
		runner.RememberOutgoing(chatID, sent.ID)
	}
	return SentMessage{ID: sent.ID, ChatID: chatID, Text: text}, nil
}

func (c *Client) postMessage(ctx context.Context, csrf string, userID, chatID int64, text string, imageID int64) (int, []byte, error) {
	objects, err := runnerObjects(userID, "", "")
	if err != nil {
		return 0, nil, err
	}
	data := map[string]any{
		"node":         chatID,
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
