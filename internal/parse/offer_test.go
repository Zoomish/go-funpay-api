package parse

import "testing"

func TestParseOfferFormChoices(t *testing.T) {
	t.Parallel()
	const page = `<form class="form-offer-editor"><div class="form-group has-feedback"><input name="price" value="1"><span class="form-control-feedback">₽</span></div><select name="server"><option value="eu">EU</option><option value="ru" selected>RU</option></select><select name="secret" hidden><option value="x" selected>x</option></select><select name="plain"><option>Text</option></select></form>`
	got, err := ParseOfferForm([]byte(page))
	if err != nil {
		t.Fatal(err)
	}
	if got.Fields["server"] != "ru" || got.Fields["secret"] != "x" {
		t.Fatalf("fields %#v", got.Fields)
	}
	server := got.Choices["server"]
	if len(server) != 2 || server[0] != (FieldChoice{Value: "eu", Label: "EU"}) || server[1] != (FieldChoice{Value: "ru", Label: "RU"}) {
		t.Fatalf("server %#v", server)
	}
	if len(got.Choices["secret"]) != 1 || got.Choices["secret"][0] != (FieldChoice{Value: "x", Label: "x"}) {
		t.Fatalf("secret %#v", got.Choices["secret"])
	}
	if len(got.Choices["plain"]) != 1 || got.Choices["plain"][0] != (FieldChoice{Value: "Text", Label: "Text"}) {
		t.Fatalf("plain %#v", got.Choices["plain"])
	}
}
