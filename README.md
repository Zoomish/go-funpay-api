# go-funpay-api

[![Go Reference](https://pkg.go.dev/badge/github.com/Zoomish/go-funpay-api.svg)](https://pkg.go.dev/github.com/Zoomish/go-funpay-api)
[![CI](https://github.com/Zoomish/go-funpay-api/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/Zoomish/go-funpay-api/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Zoomish/go-funpay-api)](https://github.com/Zoomish/go-funpay-api/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

Клиент на Go для продавца [funpay.com](https://funpay.com). У площадки нет публичного API: пакет ходит в те же страницы и POST, что и кабинет продавца.

Это не платёжный сервис с funpay.readme.io, не бот и не автовыдача. Один `Client` — один `golden_key`.

Нужен Go 1.25. Сигнатуры и ошибки методов — на [pkg.go.dev](https://pkg.go.dev/github.com/Zoomish/go-funpay-api).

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
| `CurrencyRate` | Курс из `POST /lots/calc`. Валюту аккаунта не меняет. |
| `SwitchCurrency` | Меняет валюту аккаунта и пересчитывает цены предложений. Уходит `confirmed=true`. |
| `Poll` | Один тик. Пустой `objects` не открывает страницу продаж. |
| `Sales` | Продажи дальше первой страницы, курсор `continue`. |
| `Purchases` | Покупки тем же разбором. `User` — вторая сторона, не роль покупателя. |
| `OrderFilters` | Дополнительные поля фильтра заказов для игры и раздела. |
| `FilterSales` | Первая страница продаж с этим фильтром. |
| `FilterPurchases` | Первая страница покупок с тем же фильтром. |
| `Order` | Один заказ из `POST /api/orders/get`. `NodeName` — строка узла. `Fields` — поля формы. `OfferID` — номер лота. `PaidAt` — время оплаты. Отказ протокола — `APIError`. |
| `Review` | Пишет отзыв покупателя. Запрос не повторяется. |
| `DeleteReview` | Удаляет отзыв. Запрос не повторяется. |
| `ReplyReview` | Ответ продавца на отзыв. Оценку не отправляет. |
| `Chat` | История чата. `before == 0` — хвост, иначе более старые. |
| `SendMessage` | Текст в чат. Id — `data-node-msg` принятого ответа. |
| `SendNodeMessage` | Текст в чат по числовому id или имени узла `users-X-Y`. |
| `SendOrderMessage` | Текст в чат заказа: сначала `Order`, затем узел `NodeName`. |
| `SendImage` | Картинка в чат: файл, затем сообщение с `image_id`. Тот же id. |
| `Offer` | Форма редактирования лота. csrf для чтения не нужен. `Choices` — пункты select. Пустой `amount` читается как 0. |
| `Offers` | Свои лоты раздела, включая неактивные. |
| `NewOffer` | Пустая форма раздела. `Choices` — пункты select. |
| `SaveOffer` | Сохраняет только `Fields` и csrf. |
| `Calc` | Цены покупателя по узлу и цене продавца. Запрос не повторяется. |
| `DeleteOffer` | Ставит `deleted=1` и шлёт ту же форму. |
| `Games` | Игры и разделы одним запросом главной. |
| `Catalog` | Чужие предложения. `Auto`, `Online`, `Title` и `Traits` для фильтров витрины. Цена из `data-s`. |
| `Chips` | Форма фишек раздела. |
| `SaveChips` | Сохраняет фишки. Цена вне min/max своего поля — `ErrArgument` до сети. |
| `Raise` | Поднимает лоты. Id игры и узлов передаёте вы. |
| `Refund` | Возврат по id заказа. Ведущая `#` снимается. |
| `Confirm` | Отправляет деньги продавцу. Поля и csrf — из формы на странице заказа. |
| `Buy` | Создаёт заказ и возвращает его id. Успех — JSON с формой адреса заказа. |
| `Withdraw` | Выводит сумму к получению и возвращает созданную заявку. Пустые адрес и банк СБП берутся из сохранённых. |
| `Transactions` | Операции баланса. Без фильтра и курсора — первая страница, иначе `POST /users/transactions`. |
| `Transaction` | Одна операция: статус, дата, название и сумма. |
| `Wallets` | Сохранённые реквизиты вывода. Отдельного сохранения нет: их пишет успешный вывод. |
| `Touch` | Один заход на главную. Цикл задаёт вызывающий. |

Суммы — `Money`: `Minor` хранит сотые, без `float64`. И `1 250,50 ₽`, и `10 000.00 ₽` читаются: это `125050` и `1000000` рублей. Лишние знаки в `data-s` на витрине округляются до сотых. Коэффициент комиссии в библиотеку не зашит.

`SaveOffer` отправляет только карту `Fields` и csrf. `Price`, `Amount`, `Active`, `Title`, `BuyerPrices` и `Choices` заполняются при чтении и в POST не уходят. Пустая таблица способов оплаты на форме остаётся пустой. Успех сохранения и возврата — JSON без `error` и без непустого `errors`.

## Опрос

Цикл и пауза между тиками живут у вызывающего. Параллельный `Poll` одного `Runner` — `ErrPollBusy`. `WatchPurchases` добавляет к тому же тику покупки: у такого заказа `Purchase` истинен. Без флага `Poll` смотрит только продажи.

```go
runner := funpay.NewRunner(c)
if _, err = runner.Poll(ctx); err != nil { // снимок, событий нет
    return err
}
events, err := runner.Poll(ctx)
```

Повторный `Poll` смотрит первую страницу продаж и последнюю реплику каждой закладки, если `objects` не пустой. В ответе может быть только `orders_counters` или только `chat_bookmarks`: сторона без объекта не менялась, её снимок и метка остаются. Пустой `objects` — тик без изменений: событий нет, снимок не стирается, страница продаж не запрашивается. Смена статуса того же заказа молчит. Id, который ушёл с первой страницы и вернулся, снова новый. Закладка без текста событие не даёт, но сдвигает курсор.

Если в ответе `SendMessage` или `SendImage` есть `data-node-msg` этого чата и передан тот же `Runner`, своё сообщение не придёт следующим событием, даже если чата ещё не было в снимке. Принятый ответ без этого id оставляет `SentMessage.ID` равным 0. Нет принятого `response` — `ErrParse`. `RememberOutgoing` можно звать рядом с единственным `Poll`. Параллельный `Poll` того же `Runner` — `ErrPollBusy`.

`Buy` читает форму лота и страницу подтверждения, затем один раз отправляет оплату. Возвращает id из формы адреса заказа. Доплата на странице подтверждения — `ErrInsufficientBalance`, второй запрос не уходит. Ответ без id заказа — `ErrParse`. Текст `alert-danger` — `APIError`. `Confirm` открывает страницу заказа и отправляет её форму, csrf сессии не подставляет. `OrderCard.Status` — подпись ячейки, не константа статуса заказа.

Живой запуск — в [examples/seller](examples/seller).

## Ошибки

| Ошибка | Когда |
| --- | --- |
| `ErrArgument` | Плохой аргумент, запрос не ушёл. |
| `ErrSession` | Нет csrf. |
| `ErrPollBusy` | `Poll` этого `Runner` ещё не закончился. |
| `ErrUnauthenticated` | Ответ ушёл на страницу логина. |
| `ErrForbidden` | HTTP 403. |
| `ErrRateLimited` | HTTP 429. Повтор только у идемпотентного запроса, пауза не длиннее 30 секунд. |
| `ErrMessageFlood` | Площадка отказала писать в чат слишком часто. |
| `ErrRaiseCooldown` | Поднимать лот рано. Длительность берётся из поля `wait`. |
| `ErrParse` | Страница или JSON не разобраны. Пустой успех вместо этого не возвращается. |
| `APIError` | Отказ площадки: поле `error` или `errors`, текст `alert-danger`, либо `status` заказа не `SUCCESS`. |

Вёрстка funpay.com может измениться. Тогда метод вернёт `ErrParse`.

## Участие

Баг, вопрос и предложение — через шаблоны [issues](https://github.com/Zoomish/go-funpay-api/issues/new/choose). Как устроен вклад: [CONTRIBUTING.md](CONTRIBUTING.md). Секрет и ложный успех мутации не кладут в issue: [SECURITY.md](SECURITY.md). Куда писать в остальных случаях: [SUPPORT.md](SUPPORT.md).
