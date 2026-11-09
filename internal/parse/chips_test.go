package parse

import "testing"

func TestParseChipFields(t *testing.T) {
	t.Parallel()
	const body = `<form action="/chips/saveOffers"><input name="csrf_token" value="t"><input name="offers[1][2][price]" value="3"><input type="checkbox" name="offers[1][2][active]" checked><input name="query" value="x"></form>`
	got, limits, err := ParseChipFields([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if got["offers[1][2][price]"] != "3" || got["offers[1][2][active]"] != "on" || got["query"] != "" || len(limits) != 0 {
		t.Fatalf("%#v %#v", got, limits)
	}
	const bounded = `<form action="/chips/saveOffers"><input name="offers[1][2][price]" value="" data-min="0.5" data-max="100"></form>`
	got, limits, err = ParseChipFields([]byte(bounded))
	if err != nil || limits["offers[1][2][price]"].Min != "0.5" || limits["offers[1][2][price]"].Max != "100" {
		t.Fatalf("%v %#v", err, limits)
	}
}
