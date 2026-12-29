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

func TestParseOrderKeepsFormFields(t *testing.T) {
	t.Parallel()
	const body = `{"status":"SUCCESS","data":{"AB":{"order_uid":"AB","currency":"USD","amount":"2.50","status":"paid","buyer":{"user_id":1,"name":"b"},"seller":{"user_id":2,"name":"s"},"chat":{"node_name":"users-1-2"},"type_data":{"amount":"1","player":"","fields":{"summary":{"value":{"ru":"50 stars"}},"username":{"value":"durov"},"empty":{"value":""},"missing":{"value":null}}}}}}`
	got, err := ParseOrder([]byte(body), "AB")
	if err != nil {
		t.Fatal(err)
	}
	if got.Player != "" || got.Fields["username"] != "durov" || got.Fields["summary"] != "50 stars" || got.Description != "50 stars" {
		t.Fatalf("%#v", got)
	}
	if got.Fields["empty"] != "" || got.Fields["missing"] != "" {
		t.Fatalf("empty %#v", got.Fields)
	}
}
