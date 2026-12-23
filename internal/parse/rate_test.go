package parse

import "testing"

const switchCurrencyModal = `{"modal":"<div class=\"modal fade\" tabindex=\"-1\" role=\"dialog\" aria-hidden=\"true\">\n    <div class=\"modal-dialog\">\n        <button type=\"button\" class=\"close\" data-dismiss=\"modal\" aria-label=\"Close\"><i class=\"fas fa-times\"></i></button>\n        <div class=\"modal-content\">\n                        <div class=\"modal-body\">\n                                    <p class=\"lead\">Вы начнёте получать оплату в RUB. Цены ваших предложений будут пересчитаны по&nbsp;курсу 87.129&nbsp;₽&nbsp;за&nbsp;1&nbsp;$.</p>\nЕсли вы передумаете и переключите валюту обратно, то цены могут немного измениться. Возможно, вам потребуется подредактировать их вручную.                            </div>\n                            <div class=\"modal-footer\"><button type=\"button\" class=\"btn btn-gray\" data-dismiss=\"modal\">Отменить</button>\n<button type=\"button\" class=\"btn btn-primary user-cy-switch-confirm\">Пересчитать</button>\n</div>\n                    </div>\n    </div>\n</div>"}`

func TestParseCurrencyRate(t *testing.T) {
	t.Parallel()
	got, err := ParseCurrencyRate([]byte(switchCurrencyModal))
	if err != nil {
		t.Fatal(err)
	}
	if got.Rate != "87.129" || got.From != "USD" || got.To != "RUB" {
		t.Fatalf("%#v", got)
	}
}

func TestParseCurrencyRateLocaleSymbols(t *testing.T) {
	t.Parallel()
	const body = `{"modal":"<p>You will start receiving payments in EUR. Offer prices will be recalculated at the rate of 0.011&nbsp;€ per 1&nbsp;₽.</p>"}`
	got, err := ParseCurrencyRate([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if got.Rate != "0.011" || got.From != "RUB" || got.To != "EUR" {
		t.Fatalf("%#v", got)
	}
}

func TestRateFromCalc(t *testing.T) {
	t.Parallel()
	methods := []CalcMethod{
		{Name: "Банковская карта RU", Price: "10 573.96", Unit: "₽"},
		{Name: "Банковская карта RU", Price: "122.34", Unit: "$"},
	}
	got, err := RateFromCalc(methods, "USD", "RUB")
	if err != nil {
		t.Fatal(err)
	}
	if got == "" || got[:2] != "86" {
		t.Fatalf("rate %s", got)
	}
	if _, err = RateFromCalc([]CalcMethod{{Name: "СБП", Price: "109.98", Unit: "₽"}}, "USD", "RUB"); err == nil {
		t.Fatal("pair")
	}
}

func TestParseCabinetCurrency(t *testing.T) {
	t.Parallel()
	usd, err := ParseCabinetCurrency([]byte(`<a data-cy="eur" class="user-cy-switcher">Евро</a><a data-cy="rub" class="user-cy-switcher">Рубли</a>`))
	if err != nil || usd != "USD" {
		t.Fatalf("usd %s %v", usd, err)
	}
	rub, err := ParseCabinetCurrency([]byte(`<a data-cy="usd" class="user-cy-switcher">Доллары</a><a data-cy="eur" class="user-cy-switcher">Евро</a>`))
	if err != nil || rub != "RUB" {
		t.Fatalf("rub %s %v", rub, err)
	}
}

func TestParseCurrencyRateRejects(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
	}{
		{name: "html", body: `<html>`},
		{name: "url", body: `{"url":"/"}`},
		{name: "empty modal", body: `{"modal":""}`},
		{name: "no number", body: `{"modal":"<p>курс ₽ за $</p>"}`},
		{name: "one currency", body: `{"modal":"<p>87.129 ₽</p>"}`},
		{name: "same currency", body: `{"modal":"<p>1.000 $ за 1 $</p>"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := ParseCurrencyRate([]byte(tt.body)); err == nil {
				t.Fatal("parsed")
			}
		})
	}
}
