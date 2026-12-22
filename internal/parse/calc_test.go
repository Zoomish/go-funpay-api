package parse

import "testing"

func TestParseCalc(t *testing.T) {
	t.Parallel()
	got, err := ParseCalc([]byte(`{"methods":[{"name":"СБП","price":"11.46","unit":"₽","pos":2},{"name":"Карта","price":10.5,"unit":"₽","pos":1}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "Карта" || got[0].Price != "10.5" || got[0].Unit != "₽" || got[1].Name != "СБП" || got[1].Price != "11.46" {
		t.Fatalf("%#v", got)
	}
}

func TestParseCalcRejects(t *testing.T) {
	t.Parallel()
	for _, body := range []string{`<html>`, `{}`, `{"methods":null}`, `{"methods":{}}`} {
		if _, err := ParseCalc([]byte(body)); err == nil {
			t.Fatalf("parsed %s", body)
		}
	}
}
