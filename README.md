# go-funpay-api

Клиент на Go для продавца [funpay.com](https://funpay.com). Это не платёжный сервис с funpay.readme.io и не бот.

```bash
go get github.com/Zoomish/go-funpay-api
```

Нужен Go 1.26.

`golden_key` — секрет сессии. Библиотека не пишет его в текст ошибок. Прокси и таймаут задаются своим `http.Client` в `Options.HTTPClient`.

Порядок вызовов: `New`, затем `Refresh`. Без `Refresh` методы с csrf возвращают `ErrSession`. Дальше тот же клиент читает события, пишет в чат и делает возврат.

```go
c, err := funpay.New(funpay.Options{
    GoldenKey: key,
    UserAgent: "MyService/1.0",
    Locale:    funpay.LocaleRU,
})
if err != nil {
    return err
}
if err = c.Refresh(ctx); err != nil {
    return err
}
runner := funpay.NewRunner(c)
events, err := runner.Poll(ctx)
if err != nil {
    return err
}
_, err = c.SendMessage(ctx, chatID, "текст", runner)
err = c.Refund(ctx, orderID)
```

Первый `Poll` только запоминает снимок и событий не отдаёт. Повторный `Poll` смотрит первую страницу `/orders/trade` и последнюю реплику каждой закладки. Смена статуса того же заказа молчит. Id, который ушёл с первой страницы и вернулся, снова новый. Узел чата без текста событие не даёт, но сдвигает курсор. Если `SendMessage` разобрал ответ и получил тот же `Runner`, своё сообщение не придёт следующим событием. `ErrParse` после отправки значит, что ответ не прочитан: сообщение могло уйти и прийти как входящее.

`SaveOffer` отправляет только `Fields` и подставляет csrf из сессии. `Price`, `Amount`, `Active` и `Title` — поля чтения. `SaveOffer` и `Refund` считают успехом только JSON без `error` и без непустого `errors`. Вёрстка funpay.com может измениться: страница продаж без каркаса списка и сломанная карточка дают `ErrParse`, а не пустой успех.

Рабочий каркас запуска — в [examples/seller](examples/seller).
