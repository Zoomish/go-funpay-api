package parse

import (
	"errors"
	"testing"
)

func TestParseTransactions(t *testing.T) {
	t.Parallel()
	const page = `<div class="dyn-table transactions"><div class="tc-item transaction-status-waiting" data-transaction="542023839"><span class="tc-date-time">сегодня, 2:32</span><span class="tc-title">Вывод денег #29687485</span><div class="tc-status">В процессе...</div><div class="tc-price">− 80.00 <span class="unit">₽</span></div></div></div><input name="continue" value="524519155">`
	got, next, err := ParseTransactions([]byte(page))
	if err != nil {
		t.Fatal(err)
	}
	if next != "524519155" || len(got) != 1 || got[0].ID != "542023839" || got[0].Status != TransactionWaiting || got[0].StatusText != "В процессе..." || got[0].Title != "Вывод денег #29687485" || got[0].Minor != -8000 || got[0].Currency != "RUB" {
		t.Fatalf("%s %#v", next, got)
	}
	card, err := ParseTransaction([]byte(`{"status":"complete","status_text":"Завершено","html":"<table class=\"transaction-values\"><tr><th>Дата операции</th><td>Сегодня, 2:32:35</td></tr><tr><th>Описание</th><td>Вывод денег #29687485</td></tr><tr><th>Сумма</th><td>&minus; 80 ₽</td></tr><tr><th>Лишнее</th><td>не сумма</td></tr></table>"}`))
	if err != nil || card.Status != TransactionComplete || card.StatusText != "Завершено" || card.Time != "Сегодня, 2:32:35" || card.Title != "Вывод денег #29687485" || !card.HasAmount || card.Minor != -8000 || card.Currency != "RUB" {
		t.Fatalf("%v %#v", err, card)
	}
	plain, err := ParseTransaction([]byte(`{"status":"complete","status_text":"Завершено","html":"<p>x</p>"}`))
	if err != nil || plain.Status != TransactionComplete || plain.StatusText != "Завершено" || plain.HasAmount || plain.Title != "" {
		t.Fatalf("%v %#v", err, plain)
	}
	if _, err = ParseTransaction([]byte(`{"html":"x"}`)); !errors.Is(err, errPage) {
		t.Fatalf("%v", err)
	}
}

func TestParseWallets(t *testing.T) {
	t.Parallel()
	const page = `<div class="withdraw-box" data-data="{&quot;extCurrencies&quot;:{&quot;fps&quot;:{&quot;wallets&quot;:[&quot;+70000000000&quot;]},&quot;card_rub&quot;:{&quot;wallets&quot;:[]}}}"></div><select name="wallet_extra"><option value="100000000004" class="default" data-content="&lt;span&gt;Т-Банк&lt;/span&gt;"></option></select>`
	got, err := ParseWallets([]byte(page))
	if err != nil || len(got) != 1 || got[0].Code != "fps" || len(got[0].Addresses) != 1 || got[0].Addresses[0] != "+70000000000" || got[0].Bank != "100000000004" || got[0].BankName != "Т-Банк" {
		t.Fatalf("%v %#v", err, got)
	}
}
