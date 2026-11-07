package funpay

// EventKind — вид события runner.
type EventKind int

const (
	EventNewOrder EventKind = iota + 1
	EventNewMessage
)

// Event — одно изменение с прошлого успешного опроса.
type Event struct {
	Kind    EventKind
	Order   *OrderCard
	Message *ChatNote
}

// OrderCard — краткая карточка заказа со страницы продаж или покупок.
// User — текст ячейки второй стороны, не роль покупателя.
// Status — подпись ячейки, не константа [OrderPaid].
// HasPrice ложен, если узла цены не было: Price тогда не сумма заказа.
type OrderCard struct {
	ID       string
	User     string
	Status   string
	Price    Money
	HasPrice bool
}

// ChatNote — последнее сообщение чата из закладок runner.
type ChatNote struct {
	ChatID    int64
	MessageID int64
	Author    string
	Text      string
}
