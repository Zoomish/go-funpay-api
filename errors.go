package funpay

import (
	"errors"
	"fmt"
	"time"
)

var (
	ErrGoldenKeyRequired = errors.New("funpay: golden key is required")
	ErrUserAgentRequired = errors.New("funpay: user agent is required")
	ErrLocale            = errors.New("funpay: unsupported locale")
	ErrBaseURL           = errors.New("funpay: base url")

	ErrUnauthenticated = errors.New("funpay: unauthenticated")
	ErrForbidden       = errors.New("funpay: forbidden")
	ErrRateLimited     = errors.New("funpay: rate limited")
	ErrParse           = errors.New("funpay: parse")
	ErrBodyTooLarge    = errors.New("funpay: response body exceeds 8MiB")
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

// APIError — JSON-объект с полем error или errors при HTTP 200.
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

func (e *StatusError) Is(target error) bool {
	t, ok := target.(*StatusError)
	if !ok || e == nil || t == nil {
		return false
	}
	return e.Status == t.Status
}
