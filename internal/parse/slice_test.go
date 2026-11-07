package parse

import "testing"

func TestParseOrder(t *testing.T) {
	t.Parallel()
	const body = `{"status":"SUCCESS","data":{"AB":{"order_uid":"AB","currency":"USD","amount":"2.50","status":"paid","buyer":{"user_id":1,"name":"b"},"seller":{"user_id":2,"name":"s"},"chat":{"node_name":"users-1-2"},"review":{"text":"ok","rating":5,"reply":"","hidden":false},"type_data":{"amount":"3"}}}}`
	got, err := ParseOrder([]byte(body), "AB")
	if err != nil {
		t.Fatal(err)
	}
	if got.Minor != 250 || got.Currency != "USD" || got.Quantity != 3 || got.Review == nil || got.Review.Rating != 5 || got.Review.Text != "ok" {
		t.Fatalf("%#v", got)
	}
	if _, err = ParseOrder([]byte(`{"status":"FAIL","data":{}}`), "AB"); err == nil {
		t.Fatal("status")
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
}

func TestParseChipFields(t *testing.T) {
	t.Parallel()
	const body = `<form action="/chips/saveOffers"><input name="csrf_token" value="t"><input name="offers[1][2][price]" value="3"><input type="checkbox" name="offers[1][2][active]" checked><input name="query" value="x"></form>`
	got, err := ParseChipFields([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if got["offers[1][2][price]"] != "3" || got["offers[1][2][active]"] != "on" || got["query"] != "" {
		t.Fatalf("%#v", got)
	}
}
