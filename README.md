# go-funpay-api

[![Go Reference](https://pkg.go.dev/badge/github.com/Zoomish/go-funpay-api.svg)](https://pkg.go.dev/github.com/Zoomish/go-funpay-api)
[![CI](https://github.com/Zoomish/go-funpay-api/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/Zoomish/go-funpay-api/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Zoomish/go-funpay-api)](https://github.com/Zoomish/go-funpay-api/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

Клиент на Go для продавца [funpay.com](https://funpay.com). Это не платёжный сервис с funpay.readme.io и не бот.

```bash
go get github.com/Zoomish/go-funpay-api
```

Нужен Go 1.26. Документация пакета — на [pkg.go.dev](https://pkg.go.dev/github.com/Zoomish/go-funpay-api).

`golden_key` — секрет сессии. Библиотека не пишет его в текст ошибок. Прокси и таймаут задаются своим `http.Client` в `Options.HTTPClient`.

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
```

Дальше тот же клиент читает события, пишет в чат и делает возврат. Что именно видит `Poll`, записано в godoc метода. Живой запуск — в [examples/seller](examples/seller).
