package funpay

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

const (
	// TransactionPayment — фильтр оплат для [Client.Transactions].
	TransactionPayment = "payment"
	// TransactionWithdraw — фильтр выводов для [Client.Transactions].
	TransactionWithdraw = "withdraw"
	// TransactionOrder — фильтр заказов для [Client.Transactions].
	TransactionOrder = "order"
	// TransactionOther — фильтр прочих операций для [Client.Transactions].
	TransactionOther = "other"

	// TransactionWaiting — значение [Transaction.Status]: операция ещё идёт.
	TransactionWaiting = parse.TransactionWaiting
	// TransactionComplete — значение [Transaction.Status]: операция завершена.
	TransactionComplete = parse.TransactionComplete
	// TransactionCancel — значение [Transaction.Status]: операция отменена.
	TransactionCancel = parse.TransactionCancel
)

// Transaction — строка истории баланса.
// Status — [TransactionWaiting], [TransactionComplete] или [TransactionCancel]. StatusText — подпись ячейки.
// Amount имеет смысл только при HasAmount.
type Transaction struct {
	ID         string
	Time       string
	Title      string
	Status     string
	StatusText string
	Amount     Money
	HasAmount  bool
}

// Transactions читает страницу истории баланса.
// Второй результат — курсор следующей страницы; пустая строка значит, что её нет.
// Пустые filter и cursor — первая страница. Фильтр или курсор без user id — [ErrSession].
// filter — пустая строка, [TransactionPayment], [TransactionWithdraw], [TransactionOrder] или [TransactionOther]. Иное — [ErrArgument].
func (c *Client) Transactions(ctx context.Context, filter, cursor string) ([]Transaction, string, error) {
	filter = strings.TrimSpace(filter)
	switch filter {
	case "", TransactionPayment, TransactionWithdraw, TransactionOrder, TransactionOther:
	default:
		return nil, "", fmt.Errorf("%w: filter", ErrArgument)
	}
	cursor = strings.TrimSpace(cursor)
	var (
		body []byte
		err  error
	)
	if cursor == "" && filter == "" {
		_, _, body, _, err = c.do(ctx, request{
			method:     http.MethodGet,
			path:       "/account/balance",
			idempotent: true,
		})
	} else {
		_, userID := c.session()
		if userID <= 0 {
			return nil, "", ErrSession
		}
		header := make(http.Header)
		header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
		header.Set("X-Requested-With", "XMLHttpRequest")
		form := url.Values{}
		form.Set("user_id", strconv.FormatInt(userID, 10))
		form.Set("continue", cursor)
		form.Set("filter", filter)
		_, _, body, _, err = c.do(ctx, request{
			method:     http.MethodPost,
			path:       "/users/transactions",
			header:     header,
			body:       []byte(form.Encode()),
			idempotent: true,
		})
	}
	if err != nil {
		return nil, "", err
	}
	rows, next, err := parse.ParseTransactions(body)
	if err != nil {
		return nil, "", c.parseErr(err)
	}
	out := make([]Transaction, 0, len(rows))
	for _, row := range rows {
		item := Transaction{
			ID:         row.ID,
			Time:       row.Time,
			Title:      row.Title,
			Status:     row.Status,
			StatusText: row.StatusText,
			HasAmount:  row.HasAmount,
		}
		if row.HasAmount {
			item.Amount = Money{Minor: row.Minor, Currency: row.Currency}
		}
		out = append(out, item)
	}
	return out, next, nil
}

// Transaction читает одну операцию.
// Пустой id — [ErrArgument]. Дата, название и сумма берутся из карточки, если она есть.
func (c *Client) Transaction(ctx context.Context, id string) (Transaction, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Transaction{}, fmt.Errorf("%w: transaction id", ErrArgument)
	}
	query := url.Values{}
	query.Set("id", id)
	header := make(http.Header)
	header.Set("X-Requested-With", "XMLHttpRequest")
	header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
	_, _, body, _, err := c.do(ctx, request{
		method:     http.MethodGet,
		path:       "/users/transaction",
		query:      query,
		header:     header,
		idempotent: true,
	})
	if err != nil {
		return Transaction{}, err
	}
	if err = jsonAPIResult(http.StatusOK, body, c.goldenKey); err != nil {
		return Transaction{}, err
	}
	card, err := parse.ParseTransaction(body)
	if err != nil {
		return Transaction{}, c.parseErr(err)
	}
	item := Transaction{
		ID:         id,
		Time:       card.Time,
		Title:      card.Title,
		Status:     card.Status,
		StatusText: card.StatusText,
		HasAmount:  card.HasAmount,
	}
	if card.HasAmount {
		item.Amount = Money{Minor: card.Minor, Currency: card.Currency}
	}
	return item, nil
}

// SavedWallet — сохранённые реквизиты одного канала вывода.
// Bank заполнен у СБП, если в списке банков отмечен вариант по умолчанию.
type SavedWallet struct {
	Code      string
	Addresses []string
	Bank      string
	BankName  string
}

// Wallets читает сохранённые реквизиты со страницы баланса.
func (c *Client) Wallets(ctx context.Context) ([]SavedWallet, error) {
	_, _, body, _, err := c.do(ctx, request{
		method:     http.MethodGet,
		path:       "/account/balance",
		idempotent: true,
	})
	if err != nil {
		return nil, err
	}
	rows, err := parse.ParseWallets(body)
	if err != nil {
		return nil, c.parseErr(err)
	}
	out := make([]SavedWallet, 0, len(rows))
	for _, row := range rows {
		out = append(out, SavedWallet{
			Code:      row.Code,
			Addresses: row.Addresses,
			Bank:      row.Bank,
			BankName:  row.BankName,
		})
	}
	return out, nil
}
