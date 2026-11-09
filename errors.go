package funpay

import (
	"errors"
	"fmt"
	"time"
)

var (
	// ErrGoldenKeyRequired — [New] без golden_key.
	ErrGoldenKeyRequired = errors.New("funpay: golden key is required")
	// ErrUserAgentRequired — [New] без User-Agent.
	ErrUserAgentRequired = errors.New("funpay: user agent is required")
	// ErrLocale — Options.Locale не ru, en и не uk.
	ErrLocale = errors.New("funpay: unsupported locale")
	// ErrBaseURL — Options.BaseURL не http(s) с хостом и пустым путём.
	ErrBaseURL = errors.New("funpay: base url")

	// ErrUnauthenticated — ответ ушёл на страницу логина.
	ErrUnauthenticated = errors.New("funpay: unauthenticated")
	// ErrForbidden — HTTP 403.
	ErrForbidden = errors.New("funpay: forbidden")
	// ErrRateLimited — HTTP 429, повтор исчерпан или выключен.
	ErrRateLimited = errors.New("funpay: rate limited")
	// ErrParse — страница или JSON не разобраны.
	ErrParse = errors.New("funpay: parse")
	// ErrBodyTooLarge — тело ответа больше 8 МиБ.
	ErrBodyTooLarge = errors.New("funpay: response body exceeds 8MiB")

	// ErrSession — csrf ещё не загружен через [Refresh].
	ErrSession = errors.New("funpay: session is not loaded")

	// ErrArgument — аргумент не принят.
	// У [Client.Withdraw] пустые адрес и банк СБП проверяются после чтения сохранённых реквизитов.
	ErrArgument = errors.New("funpay: invalid argument")

	// ErrMessageFlood — площадка отказала писать слишком часто.
	ErrMessageFlood = errors.New("funpay: message flood")

	// ErrRaiseCooldown — поднимать лот рано.
	ErrRaiseCooldown = errors.New("funpay: raise cooldown")
	// ErrRaiseIncomplete — в ответе подъёма есть url, запрос не завершён.
	ErrRaiseIncomplete = errors.New("funpay: raise incomplete")

	// ErrInsufficientBalance — на странице подтверждения доплата больше нуля.
	ErrInsufficientBalance = errors.New("funpay: insufficient balance")

	// ErrTwoFactor — подтверждение вывода требует код, а Code пуст.
	ErrTwoFactor = errors.New("funpay: two factor required")

	// ErrPollBusy — Poll этого Runner ещё не закончился.
	ErrPollBusy = errors.New("funpay: poll already running")
)

// RateLimitedError возвращается, когда повтор после 429 исчерпан или отключён.
// Unwrap даёт [ErrRateLimited].
type RateLimitedError struct {
	RetryAfter time.Duration
}

func (e *RateLimitedError) Error() string {
	if e == nil {
		return ErrRateLimited.Error()
	}
	return fmt.Sprintf("funpay: rate limited, retry after %s", e.RetryAfter)
}

func (e *RateLimitedError) Unwrap() error {
	return ErrRateLimited
}

// APIError — отказ, который площадка назвала в теле ответа.
// Status — код HTTP, на котором отказ увидели.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	if e == nil {
		return "funpay: api error"
	}
	if e.Code != "" {
		return fmt.Sprintf("funpay: api status %d code %s: %s", e.Status, e.Code, e.Message)
	}
	return fmt.Sprintf("funpay: api status %d: %s", e.Status, e.Message)
}

// StatusError — ответ не 2xx, который не сведён к 403, 429 или уходу на логин.
type StatusError struct {
	Status int
}

func (e *StatusError) Error() string {
	if e == nil {
		return "funpay: status"
	}
	return fmt.Sprintf("funpay: status %d", e.Status)
}

// Is совпадает с другим StatusError при равном Status.
func (e *StatusError) Is(target error) bool {
	t, ok := target.(*StatusError)
	if !ok || e == nil || t == nil {
		return false
	}
	return e.Status == t.Status
}

// RaiseCooldownError — лот поднять рано. Unwrap даёт [ErrRaiseCooldown].
type RaiseCooldownError struct {
	Wait time.Duration
}

func (e *RaiseCooldownError) Error() string {
	if e == nil {
		return ErrRaiseCooldown.Error()
	}
	return fmt.Sprintf("funpay: raise cooldown %s", e.Wait)
}

func (e *RaiseCooldownError) Unwrap() error {
	return ErrRaiseCooldown
}

// InsufficientBalanceError — баланса не хватает на заказ. Unwrap даёт [ErrInsufficientBalance].
// Available — остаток на странице подтверждения, Due — доплата.
type InsufficientBalanceError struct {
	Available Money
	Due       Money
}

func (e *InsufficientBalanceError) Error() string {
	if e == nil {
		return ErrInsufficientBalance.Error()
	}
	return fmt.Sprintf("funpay: insufficient balance %d %s, due %d %s", e.Available.Minor, e.Available.Currency, e.Due.Minor, e.Due.Currency)
}

func (e *InsufficientBalanceError) Unwrap() error {
	return ErrInsufficientBalance
}
