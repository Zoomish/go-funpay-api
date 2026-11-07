package funpay

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

// ChatMessage — одно сообщение ленты.
// Image истинен, если в сообщении есть картинка. Текст при этом может быть пустым.
type ChatMessage struct {
	ID      int64
	Author  string
	Text    string
	Time    string
	HasText bool
	Image   bool
}

// ChatPage — кусок переписки.
// Before — id, который передать следующим вызовом, чтобы взять более старые.
// Ноль значит, что более старой страницы нет.
type ChatPage struct {
	Messages []ChatMessage
	Before   int64
}

// Chat читает переписку. before == 0 — хвост со страницы чата.
// Ненулевой before запрашивает более старые сообщения.
func (c *Client) Chat(ctx context.Context, chatID, before int64) (ChatPage, error) {
	if chatID <= 0 || before < 0 {
		return ChatPage{}, fmt.Errorf("%w: chat", ErrArgument)
	}
	if before == 0 {
		return c.chatPage(ctx, chatID)
	}
	return c.chatOlder(ctx, chatID, before)
}

func (c *Client) chatPage(ctx context.Context, chatID int64) (ChatPage, error) {
	query := url.Values{}
	query.Set("node", strconv.FormatInt(chatID, 10))
	_, _, body, _, err := c.do(ctx, request{
		method:     http.MethodGet,
		path:       "/chat/",
		query:      query,
		idempotent: true,
	})
	if err != nil {
		return ChatPage{}, err
	}
	lines, err := parse.ParseChatPage(body)
	if err != nil {
		return ChatPage{}, fmt.Errorf("%w: %v", ErrParse, err)
	}
	return chatPage(lines, true), nil
}

func (c *Client) chatOlder(ctx context.Context, chatID, before int64) (ChatPage, error) {
	query := url.Values{}
	query.Set("node", strconv.FormatInt(chatID, 10))
	query.Set("last_message", strconv.FormatInt(before, 10))
	header := make(http.Header)
	header.Set("X-Requested-With", "XMLHttpRequest")
	_, _, body, _, err := c.do(ctx, request{
		method:     http.MethodGet,
		path:       "/chat/history",
		query:      query,
		header:     header,
		idempotent: true,
	})
	if err != nil {
		return ChatPage{}, err
	}
	lines, more, err := parse.ParseChatHistory(body)
	if err != nil {
		return ChatPage{}, fmt.Errorf("%w: %v", ErrParse, err)
	}
	return chatPage(lines, more), nil
}

func chatPage(lines []parse.ChatLine, more bool) ChatPage {
	out := ChatPage{Messages: make([]ChatMessage, 0, len(lines))}
	var oldest int64
	for _, line := range lines {
		out.Messages = append(out.Messages, ChatMessage{
			ID:      line.ID,
			Author:  line.Author,
			Text:    line.Text,
			Time:    line.Time,
			HasText: line.HasText,
			Image:   line.Image,
		})
		if line.ID > 0 && (oldest == 0 || line.ID < oldest) {
			oldest = line.ID
		}
	}
	if more && oldest > 0 {
		out.Before = oldest
	}
	return out
}
