package funpay

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestChat(t *testing.T) {
	t.Parallel()
	const page = `<div class="chat-message-list"><div class="chat-msg-item chat-msg-with-head" id="message-5"><div class="media-user-name"><a class="chat-msg-author-link">bob</a><div class="chat-msg-date">18:48</div></div><div class="chat-msg-text">hi</div></div><div class="chat-msg-item" id="message-6"><div class="chat-msg-text"><a class="chat-img-link" href="/a.jpg">pic</a></div></div></div>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/chat/history" {
			_, _ = io.WriteString(w, `{"chat":{"messages":[{"html":"<div class=\"chat-msg-item\" id=\"message-2\"><div class=\"chat-msg-text\">old</div></div>"}],"hasHistory":false}}`)
			return
		}
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	got, err := c.Chat(context.Background(), 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Messages) != 2 || got.Messages[0].Author != "bob" || got.Messages[0].Text != "hi" || got.Messages[0].Time != "18:48" || !got.Messages[1].Image || got.Before != 5 {
		t.Fatalf("%#v", got)
	}
	older, err := c.Chat(context.Background(), 10, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(older.Messages) != 1 || older.Messages[0].Text != "old" || older.Before != 0 {
		t.Fatalf("%#v", older)
	}
}
