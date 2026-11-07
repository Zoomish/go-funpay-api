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

Первый `Poll` только запоминает снимок и событий не отдаёт. Повторный `Poll` отдаёт новые заказы и сообщения. Если в `SendMessage` передан тот же `Runner`, своё сообщение не придёт следующим событием.

Остальные методы: `Profile`, `Balance`, `Offer`, `SaveOffer`, `Raise`. Суммы — `Money` в сотых долях валюты, без `float64`.

Вёрстка funpay.com может измениться. Тогда метод вернёт `ErrParse`, а не пустой успех. `SaveOffer` и `Refund` считают успехом только JSON без `error` и без непустого `errors`.

Рабочий каркас запуска — в [examples/seller](examples/seller).
