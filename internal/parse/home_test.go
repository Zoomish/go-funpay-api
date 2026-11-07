package parse

import "testing"

func TestParseHomeUsesFirstName(t *testing.T) {
	t.Parallel()
	const page = `<html><body data-app-data='{"userId":1,"csrf-token":"t","locale":"ru"}'>` +
		`<div class="user-link-name">Zoomish5<span>Zoomish5</span></div>` +
		`<div class="user-link-name">Other</div>` +
		`<span class="badge badge-balance">1 663,00 ₽</span></body></html>`
	got, err := ParseHome([]byte(page))
	if err != nil {
		t.Fatal(err)
	}
	if got.Username != "Zoomish5" {
		t.Fatalf("username %q", got.Username)
	}
	if got.Badge.Minor != 166300 || got.Badge.Currency != "RUB" {
		t.Fatalf("badge %#v", got.Badge)
	}
}
