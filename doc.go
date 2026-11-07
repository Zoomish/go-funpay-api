// Пакет funpay — HTTP-клиент продавца funpay.com.
//
// Сначала [New], затем [Client.Refresh]. Дальше [Client.Profile], [Client.Balance],
// [NewRunner], [Runner.Poll], [Client.SendMessage], [Client.Offer], [Client.SaveOffer],
// [Client.Raise] и [Client.Refund].
//
// Деньги — [Money]. golden_key не попадает в текст ошибок.
package funpay
