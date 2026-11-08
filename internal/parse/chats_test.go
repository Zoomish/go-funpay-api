package parse

import (
	"errors"
	"os"
	"testing"
)

func TestParseBookmarks(t *testing.T) {
	body, err := os.ReadFile("../../testdata/runner_bookmarks.html")
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseBookmarks(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != 10 || got[0].MessageID != 100 || got[0].Author != "Alice" || got[0].Text != "hello" || !got[0].HasText {
		t.Fatalf("%#v", got)
	}
}

func TestParseBookmarksEdges(t *testing.T) {
	t.Parallel()
	empty, err := ParseBookmarks([]byte(`<div class="contact-list"></div>`))
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty %#v %v", empty, err)
	}
	mark := "a\u2063b"
	kept, err := ParseBookmarks([]byte(`<div class="contact-list"><a class="contact-item" data-id="3" data-node-msg="1"><div class="media-user-name">A</div><div class="contact-item-message"> ` + mark + ` </div></a></div>`))
	if err != nil {
		t.Fatal(err)
	}
	if kept[0].Text != mark {
		t.Fatalf("%q", kept[0].Text)
	}
	_, err = ParseBookmarks([]byte(`<div class="contact-list"><a class="contact-item" data-node-msg="1"></a></div>`))
	if !errors.Is(err, errChat) {
		t.Fatalf("got %v", err)
	}
	_, err = ParseBookmarks([]byte(`<a class="contact-item" data-id="1" data-node-msg="1"></a>`))
	if !errors.Is(err, errChat) {
		t.Fatalf("list %v", err)
	}
}

func TestParseChatHistory(t *testing.T) {
	t.Parallel()
	const body = `{"chat":{"hasHistory":true,"messages":[{"html":"<div class=\"chat-msg-item chat-msg-with-head\" id=\"message-4\"><div class=\"media-user-name\">FunPay<div class=\"chat-msg-date\">29.09.26</div></div><div class=\"chat-msg-text\">alert</div></div>"}]}}`
	lines, more, err := ParseChatHistory([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if !more || len(lines) != 1 || lines[0].Author != "FunPay" || lines[0].Text != "alert" || lines[0].Time != "29.09.26" || lines[0].ID != 4 {
		t.Fatalf("%#v more %t", lines, more)
	}
	if _, _, err = ParseChatHistory([]byte(`{"chat":{"messages":[{"html":"<p>alert</p>"}],"hasHistory":false}}`)); !errors.Is(err, errChat) {
		t.Fatalf("html %v", err)
	}
	lines, more, err = ParseChatHistory([]byte(`{"chat":{"messages":[],"hasHistory":false}}`))
	if err != nil || more || len(lines) != 0 {
		t.Fatalf("empty %#v %v", lines, err)
	}
}
