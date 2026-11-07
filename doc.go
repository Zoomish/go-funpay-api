// Пакет funpay — HTTP-клиент продавца funpay.com.
//
// Вызовите [New] с [Options]: обязательны GoldenKey и UserAgent.
// [DefaultBaseURL] используется, если BaseURL пуст. Локаль по умолчанию [LocaleRU].
// Для [LocaleEN] и [LocaleUK] префикс локали добавляется к путям страниц
// и не добавляется к путям /api/ и /runner/. Локаль и BaseURL после [New] не меняются.
//
// Деньги — тип [Money]. Minor хранит сотые доли единицы валюты, без float64.
//
// Ответ 403 — [ErrForbidden]. Уход на /account/login — [ErrUnauthenticated].
// Идемпотентный запрос после такого ухода один раз повторяется следом за [Refresh].
// Ответ 429 у идемпотентного запроса повторяется с паузой не длиннее 30 секунд,
// затем возвращается [RateLimitedError] ([ErrRateLimited]).
// Пустой csrf у методов, которым он нужен, — [ErrSession].
// JSON-объект с полем error или errors при HTTP 200 — [APIError].
//
// golden_key не попадает в текст ошибок.
package funpay
