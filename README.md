# go-funpay-api

[![Go Reference](https://pkg.go.dev/badge/github.com/Zoomish/go-funpay-api.svg)](https://pkg.go.dev/github.com/Zoomish/go-funpay-api)
[![CI](https://github.com/Zoomish/go-funpay-api/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/Zoomish/go-funpay-api/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Zoomish/go-funpay-api)](https://github.com/Zoomish/go-funpay-api/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

Клиент на Go для продавца [funpay.com](https://funpay.com). У площадки нет публичного API: пакет ходит в те же страницы и POST, что и кабинет продавца.

Это не платёжный сервис с funpay.readme.io, не бот и не автовыдача. Один `Client` — один `golden_key`.

Нужен Go 1.26. Сигнатуры и ошибки методов — на [pkg.go.dev](https://pkg.go.dev/github.com/Zoomish/go-funpay-api).

## Установка

```bash
go get github.com/Zoomish/go-funpay-api
```

`golden_key` — секрет сессии из cookie браузера. Библиотека не пишет его в текст ошибок. Прокси и таймаут задаются своим `http.Client` в `Options.HTTPClient`. Локаль по умолчанию `ru`; `en` и `uk` добавляют префикс только к страницам, не к `/api/` и `/runner/`. После `New` локаль и `BaseURL` не меняются.

## Старт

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

`Refresh` читает `userId` и csrf с главной. Пока сессия пустая, методы с csrf возвращают `ErrSession`.

## Методы

| Метод | Что делает |
| --- | --- |
| `Profile` | Ник и бейдж баланса с главной. Заодно обновляет csrf. |
| `Balance` | RUB, USD и EUR со страницы лота. Сессия не нужна. |
| `Poll` | Один тик: новые заказы и новые сообщения с первой страницы продаж. |
| `Sales` | Продажи дальше первой страницы, курсор `continue`. |
| `Purchases` | Покупки тем же разбором карточек. |
| `Order` | Один заказ из `POST /api/orders/get`, включая отзыв. |
| `Review` | Пишет отзыв. Запрос не повторяется. |
| `Chat` | История чата. `before == 0` — хвост, иначе более старые. |
| `SendMessage` | Текст в чат. Запрос не повторяется. |
| `Offer` | Форма редактирования лота. |
| `NewOffer` | Пустая форма раздела. |
| `SaveOffer` | Сохраняет `Fields` и подставляет csrf из сессии. |
| `DeleteOffer` | Ставит `deleted=1` и шлёт ту же форму. |
| `Chips` | Форма фишек раздела. |
| `SaveChips` | Сохраняет фишки. Запрос не повторяется. |
| `Raise` | Поднимает лоты. Id игры и узлов передаёте вы. |
| `Refund` | Возврат по id заказа. Ведущая `#` снимается. |
| `Buy` | Создаёт заказ на лот. Запрос не повторяется. |
| `Withdraw` | Заявка на вывод. Запрос не повторяется. |
| `Touch` | Один заход на главную. Цикл задаёт вызывающий. |

Суммы — `Money`: `Minor` хранит сотые, без `float64`. И `1 250,50 ₽`, и `10 000.00 ₽` читаются: это `125050` и `1000000` рублей.

`SaveOffer` отправляет только карту `Fields`. `Price`, `Amount`, `Active` и `Title` заполняются при чтении и в POST сами не уходят. Успех сохранения и возврата — JSON без `error` и без непустого `errors`.

## Опрос

Цикл и пауза между тиками живут у вызывающего. Один `Runner` обслуживает одну горутину.

```go
runner := funpay.NewRunner(c)
if _, err = runner.Poll(ctx); err != nil { // снимок, событий нет
    return err
}
events, err := runner.Poll(ctx)
```

Повторный `Poll` смотрит первую страницу `/orders/trade` и последнюю реплику каждой закладки. Смена статуса того же заказа молчит. Id, который ушёл с первой страницы и вернулся, снова новый. Узел чата без текста событие не даёт, но сдвигает курсор. Ответ `{"objects":[]}` — тик без изменений: событий нет, снимок не стирается, страница заказов в этот раз не запрашивается.

Если в ответе `SendMessage` есть id сообщения и передан тот же `Runner`, своё сообщение не придёт следующим событием. Id берётся из `data-node-msg` закладки в этом ответе. Если площадка приняла текст, но id не прислала, `SentMessage.ID` равен 0 и следующий `Poll` может показать его как входящее. `ErrParse` значит, что приёма в ответе нет.

Живой запуск — в [examples/seller](examples/seller).

## Ошибки

| Ошибка | Когда |
| --- | --- |
| `ErrArgument` | Плохой аргумент, запрос не ушёл. |
| `ErrSession` | Нет csrf. |
| `ErrUnauthenticated` | Ответ ушёл на страницу логина. |
| `ErrForbidden` | HTTP 403. |
| `ErrRateLimited` | HTTP 429. Повтор только у идемпотентного запроса, пауза не длиннее 30 секунд. |
| `ErrMessageFlood` | Площадка отказала писать в чат слишком часто. |
| `ErrRaiseCooldown` | Поднимать лот рано. Длительность берётся из поля `wait`. |
| `ErrParse` | Страница или JSON не разобраны. Пустой успех вместо этого не возвращается. |

Вёрстка funpay.com может измениться. Тогда метод вернёт `ErrParse`.

## Участие

Баг, вопрос и предложение — через шаблоны [issues](https://github.com/Zoomish/go-funpay-api/issues/new/choose). Как устроен вклад: [CONTRIBUTING.md](CONTRIBUTING.md). Секрет и ложный успех мутации не кладут в issue: [SECURITY.md](SECURITY.md). Куда писать в остальных случаях: [SUPPORT.md](SUPPORT.md).
