package funpay

// EventKind — вид события runner.
type EventKind int

const (
	// EventNewOrder — на первой странице продаж или покупок появился id, которого не было в снимке.
	EventNewOrder EventKind = iota + 1
	// EventNewMessage — у чата появилось более новое сообщение, и в нём есть текст.
	EventNewMessage
)

// Event — одно изменение с прошлого успешного опроса.
// Purchase истинен, если заказ пришёл со страницы покупок.
type Event struct {
	Kind     EventKind
	Order    *OrderCard
	Message  *ChatNote
	Purchase bool
}

// OrderCard — карточка со страницы продаж или покупок.
// User и Status — подписи ячеек, не роль и не [OrderPaid]. Без узла цены HasPrice ложен.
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
