package funpay

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
)

// SendImage отправляет картинку в чат. Загрузка файла и сообщение — два запроса, и ни один не повторяется.
// Пустой срез или chatID <= 0 — [ErrArgument]. Пустая сессия — [ErrSession]. Слишком часто — [ErrMessageFlood]. Иной отказ — [APIError].
// Принятый ответ без id оставляет [SentMessage.ID] равным 0. Если runner не nil, ненулевой id запоминается как исходящий.
func (c *Client) SendImage(ctx context.Context, chatID int64, png []byte, runner *Runner) (SentMessage, error) {
	if chatID <= 0 {
		return SentMessage{}, fmt.Errorf("%w: chat id", ErrArgument)
	}
	if len(png) == 0 {
		return SentMessage{}, fmt.Errorf("%w: image", ErrArgument)
	}
	csrf, userID := c.session()
	if csrf == "" || userID <= 0 {
		return SentMessage{}, ErrSession
	}
	fileID, err := c.uploadChatImage(ctx, png)
	if err != nil {
		return SentMessage{}, err
	}
	status, body, err := c.postMessage(ctx, csrf, userID, chatID, "", fileID)
	if err != nil {
		return SentMessage{}, err
	}
	return c.sentMessage(status, body, chatID, "", runner)
}

func (c *Client) uploadChatImage(ctx context.Context, png []byte) (int64, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", `form-data; name="file"; filename="image.png"`)
	header.Set("Content-Type", "image/png")
	part, err := writer.CreatePart(header)
	if err != nil {
		return 0, fmt.Errorf("funpay: image: %w", err)
	}
	if _, err = part.Write(png); err != nil {
		return 0, fmt.Errorf("funpay: image: %w", err)
	}
	if err = writer.Close(); err != nil {
		return 0, fmt.Errorf("funpay: image: %w", err)
	}
	reqHeader := make(http.Header)
	reqHeader.Set("Content-Type", writer.FormDataContentType())
	reqHeader.Set("Accept", "*/*")
	reqHeader.Set("X-Requested-With", "XMLHttpRequest")
	status, _, body, _, err := c.do(ctx, request{
		method:     http.MethodPost,
		path:       "/file/addChatImage",
		header:     reqHeader,
		body:       buf.Bytes(),
		idempotent: false,
	})
	if err != nil {
		if status == http.StatusBadRequest {
			if api := c.apiError(status, body); api != nil {
				return 0, api
			}
		}
		return 0, err
	}
	return chatFileID(body, c.goldenKey)
}

func chatFileID(body []byte, secret string) (int64, error) {
	if err := jsonAPIResult(http.StatusOK, body, secret); err != nil {
		return 0, err
	}
	var doc struct {
		FileID json.RawMessage `json:"fileId"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(body), &doc); err != nil {
		return 0, fmt.Errorf("%w: image", ErrParse)
	}
	raw := bytes.TrimSpace(doc.FileID)
	if len(raw) == 0 || string(raw) == "null" {
		return 0, fmt.Errorf("%w: image", ErrParse)
	}
	if raw[0] == '"' {
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return 0, fmt.Errorf("%w: image", ErrParse)
		}
		raw = []byte(strings.TrimSpace(text))
	}
	id, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%w: image", ErrParse)
	}
	return id, nil
}
