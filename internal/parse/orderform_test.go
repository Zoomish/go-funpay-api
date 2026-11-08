package parse

import (
	"errors"
	"strings"
	"testing"
)

func TestOrderForms(t *testing.T) {
	t.Parallel()
	action, fields, err := BuyForm([]byte(`<form action="https://funpay.com/orders/new"><input type="hidden" name="csrf_token" value="t"><input name="preview" value="1"><input name="username" value=""><select name="method"><option value="0"></option><option value="7" selected>card</option></select><input name="amount" value="1"></form>`))
	if err != nil || !strings.Contains(action, "orders/new") || fields["preview"] != "1" || fields["method"] != "7" || fields["csrf_token"] != "t" || fields["username"] != "" {
		t.Fatalf("%v %s %#v", err, action, fields)
	}
	action, fields, err = PayForm([]byte(`<form action="" method="post" class="margin-top js-form-payment"><input name="csrf_token" value="t"><input name="gate" value="22"><input name="offer_id" value="9"><input name="amount" value="1"><input name="player" value=""></form>`))
	if err != nil || action != "" || fields["gate"] != "22" || fields["offer_id"] != "9" || fields["player"] != "" {
		t.Fatalf("%v %q %#v", err, action, fields)
	}
	action, fields, err = CompleteForm([]byte(`<form action="https://funpay.com/orders/complete"><input name="csrf_token" value="page"><input name="id" value="BV3UAHKV"></form>`))
	if err != nil || !strings.Contains(action, "orders/complete") || fields["csrf_token"] != "page" || fields["id"] != "BV3UAHKV" {
		t.Fatalf("%v %s %#v", err, action, fields)
	}
	due, available, err := ConfirmationPay([]byte(`<span class="js-balance-total">0.50</span><span class="js-balance-unit">₽</span><span class="js-payment-sum">1.22</span><span class="js-payment-unit">₽</span>`))
	if err != nil || due.Minor != 122 || due.Currency != "RUB" || available.Minor != 50 || available.Currency != "RUB" {
		t.Fatalf("%v %#v %#v", err, due, available)
	}
	if _, _, err = ConfirmationPay([]byte(`<p>нет</p>`)); !errors.Is(err, errPage) {
		t.Fatalf("pay %v", err)
	}
	if _, _, err = PayForm([]byte(`<p>нет</p>`)); !errors.Is(err, errPage) {
		t.Fatalf("%v", err)
	}
}
