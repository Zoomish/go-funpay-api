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
