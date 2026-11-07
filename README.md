# go-funpay-api

Клиент на Go для продавца [funpay.com](https://funpay.com). Это не платёжный сервис с funpay.readme.io и не бот.

```bash
go get github.com/Zoomish/go-funpay-api
```

Нужен Go 1.26.

`golden_key` — секрет сессии. Библиотека не пишет его в текст ошибок.

Сейчас в пакете каркас: `funpay.New`, сборка URL, транспорт и ошибки. Методов площадки ещё нет.

```go
c, err := funpay.New(funpay.Options{
    GoldenKey: key,
    UserAgent: "MyService/1.0",
    Locale:    funpay.LocaleRU,
})
```

Прокси и таймаут задаются своим `http.Client` в `Options.HTTPClient`.
