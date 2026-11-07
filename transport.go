package funpay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type request struct {
	method             string
	path               string
	query              url.Values
	header             http.Header
	body               []byte
	idempotent         bool
	expectJSON         bool
	skipSessionRefresh bool
}

func (c *Client) resolve(path string, query url.Values) *url.URL {
	p := path
	if p == "" {
		p = "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if localePrefix(c.locale, p) {
		p = "/" + string(c.locale) + p
	}
	u := c.baseURL.ResolveReference(&url.URL{Path: p})
	if len(query) > 0 {
		u.RawQuery = query.Encode()
	}
	return u
}

func localePrefix(locale Locale, path string) bool {
	if locale == "" || locale == LocaleRU {
		return false
	}
	if path == "/runner" || strings.HasPrefix(path, "/runner/") {
		return false
	}
	if path == "/api" || strings.HasPrefix(path, "/api/") {
		return false
	}
	return true
}

func (c *Client) do(ctx context.Context, r request) (int, http.Header, []byte, *url.URL, error) {
	attempts := 1
	if r.idempotent {
		attempts = c.maxRetries + 1
	}
	refreshed := false
	var (
		status int
		header http.Header
		body   []byte
		final  *url.URL
		err    error
	)
	for try := 0; try < attempts; try++ {
		status, header, body, final, err = c.roundTrip(ctx, r)
		if err != nil {
			return status, header, body, final, err
		}
		if loginURL(final) {
			if !r.idempotent || r.skipSessionRefresh || refreshed {
				return status, header, body, final, ErrUnauthenticated
			}
			if err = c.Refresh(ctx); err != nil {
				return status, header, body, final, err
			}
			refreshed = true
			try--
			continue
		}
		if status == http.StatusForbidden {
			return status, header, body, final, ErrForbidden
		}
		if status == http.StatusTooManyRequests {
			delay := c.backoff(try, header)
			if !r.idempotent || try+1 >= attempts {
				return status, header, body, final, &RateLimitedError{RetryAfter: delay}
			}
			if err = c.sleep.Sleep(ctx, delay); err != nil {
				return status, header, body, final, err
			}
			continue
		}
		if r.expectJSON && status == http.StatusOK {
			if apiErr := c.jsonError(status, body); apiErr != nil {
				return status, header, body, final, apiErr
			}
		}
		if status < 200 || status >= 300 {
			return status, header, body, final, &StatusError{Status: status}
		}
		return status, header, body, final, nil
	}
	return status, header, body, final, err
}

func (c *Client) roundTrip(ctx context.Context, r request) (int, http.Header, []byte, *url.URL, error) {
	method := r.method
	if method == "" {
		method = http.MethodGet
	}
	u := c.resolve(r.path, r.query)
	var body io.Reader
	if len(r.body) > 0 {
		body = bytes.NewReader(r.body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return 0, nil, nil, u, redactWrap(c.goldenKey, err)
	}
	header := r.header.Clone()
	if header == nil {
		header = make(http.Header)
	}
	header.Set("User-Agent", c.userAgent)
	req.Header = header

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, nil, u, redactWrap(c.goldenKey, err)
	}
	defer resp.Body.Close()

	buf, err := readLimit(resp.Body, maxBodyBytes)
	if err != nil {
		return resp.StatusCode, resp.Header.Clone(), nil, finalURL(resp, u), err
	}
	return resp.StatusCode, resp.Header.Clone(), buf, finalURL(resp, u), nil
}

func finalURL(resp *http.Response, fallback *url.URL) *url.URL {
	if resp != nil && resp.Request != nil && resp.Request.URL != nil {
		return resp.Request.URL
	}
	return fallback
}

func loginURL(u *url.URL) bool {
	if u == nil {
		return false
	}
	return strings.Contains(u.Path, "/account/login")
}

func readLimit(r io.Reader, limit int64) ([]byte, error) {
	buf, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("funpay: read body: %w", err)
	}
	if int64(len(buf)) > limit {
		return nil, ErrBodyTooLarge
	}
	return buf, nil
}

func (c *Client) backoff(attempt int, header http.Header) time.Duration {
	delay := c.backoffMin
	for i := 0; i < attempt; i++ {
		if delay >= c.backoffMax {
			delay = c.backoffMax
			break
		}
		next := delay * 2
		if next < delay || next > c.backoffMax {
			delay = c.backoffMax
			break
		}
		delay = next
	}
	if ra := retryAfter(header); ra > delay {
		delay = ra
	}
	if delay > maxBackoff {
		delay = maxBackoff
	}
	return delay
}

func retryAfter(header http.Header) time.Duration {
	if header == nil {
		return 0
	}
	v := strings.TrimSpace(header.Get("Retry-After"))
	if v == "" {
		return 0
	}
	secs, err := strconv.Atoi(v)
	if err == nil {
		if secs <= 0 {
			return 0
		}
		return time.Duration(secs) * time.Second
	}
	when, err := http.ParseTime(v)
	if err != nil {
		return 0
	}
	d := time.Until(when)
	if d <= 0 {
		return 0
	}
	return d
}

func (c *Client) jsonError(status int, body []byte) error {
	trim := bytes.TrimSpace(body)
	if len(trim) == 0 || trim[0] != '{' {
		if len(trim) == 0 || json.Valid(trim) {
			return nil
		}
		return fmt.Errorf("%w: json", ErrParse)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(trim, &raw); err != nil {
		return wrapParse(c.goldenKey, err)
	}
	code, msg, ok := jsonProblem(raw["error"])
	if !ok {
		code, msg, ok = jsonProblem(raw["errors"])
	}
	if !ok {
		return nil
	}
	return &APIError{
		Status:  status,
		Code:    redact(c.goldenKey, code),
		Message: redact(c.goldenKey, msg),
	}
}

func jsonAPIResult(status int, body []byte, secret string) error {
	if status != http.StatusOK || !jsonObject(body) {
		return fmt.Errorf("%w: json", ErrParse)
	}
	trim := bytes.TrimSpace(body)
	var doc struct {
		Error  json.RawMessage `json:"error"`
		Errors json.RawMessage `json:"errors"`
		Msg    string          `json:"msg"`
	}
	if err := json.Unmarshal(trim, &doc); err != nil {
		return fmt.Errorf("%w: json", ErrParse)
	}
	if code, text, bad := actionProblem(doc.Error, doc.Msg); bad {
		return &APIError{
			Status:  status,
			Code:    redact(secret, code),
			Message: redact(secret, text),
		}
	}
	if code, text, bad := jsonProblem(doc.Errors); bad {
		return &APIError{
			Status:  status,
			Code:    redact(secret, code),
			Message: redact(secret, text),
		}
	}
	return nil
}

func actionProblem(raw json.RawMessage, msg string) (string, string, bool) {
	val := bytes.TrimSpace(raw)
	if len(val) == 0 || string(val) == "null" || string(val) == "false" {
		return "", "", false
	}
	fallback := strings.TrimSpace(msg)
	var text string
	if err := json.Unmarshal(val, &text); err == nil {
		text = strings.TrimSpace(text)
		if text == "" {
			return "", "", false
		}
		if fallback != "" {
			return "", fallback, true
		}
		return "", text, true
	}
	if string(val) == "true" {
		if fallback != "" {
			return "", fallback, true
		}
		return "", "true", true
	}
	if code, message, ok := jsonProblem(val); ok {
		if message == "" {
			message = fallback
		}
		if message == "" {
			message = code
		}
		return code, message, true
	}
	if len(val) > 0 && (val[0] == '{' || val[0] == '[' || val[0] == '-' || (val[0] >= '0' && val[0] <= '9')) {
		if fallback != "" {
			return "", fallback, true
		}
		return "", string(val), true
	}
	return "", "", false
}

func jsonProblem(raw json.RawMessage) (code, msg string, ok bool) {
	if len(bytes.TrimSpace(raw)) == 0 || string(raw) == "null" || string(raw) == "false" {
		return "", "", false
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		if text == "" {
			return "", "", false
		}
		return "", text, true
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err == nil {
		if len(items) == 0 {
			return "", "", false
		}
		var parts []string
		for _, item := range items {
			c, m, found := jsonProblem(item)
			if !found {
				continue
			}
			if c != "" && code == "" {
				code = c
			}
			if m != "" {
				parts = append(parts, m)
			}
		}
		if code == "" && len(parts) == 0 {
			return "", "", false
		}
		return code, strings.Join(parts, "; "), true
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err == nil {
		if len(obj) == 0 {
			return "", "", false
		}
		code = jsonString(obj["code"])
		msg = jsonString(obj["message"])
		if msg == "" {
			msg = jsonString(obj["text"])
		}
		if code == "" && msg == "" {
			keys := make([]string, 0, len(obj))
			for k := range obj {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			parts := make([]string, 0, len(keys))
			for _, k := range keys {
				if v := jsonScalar(obj[k]); v != "" {
					parts = append(parts, k+"="+v)
				}
			}
			if len(parts) == 0 {
				return "", "", false
			}
			return "", strings.Join(parts, "; "), true
		}
		return code, msg, true
	}
	return "", "", false
}

func jsonScalar(raw json.RawMessage) string {
	if s := jsonString(raw); s != "" {
		return s
	}
	t := strings.TrimSpace(string(raw))
	if t == "" || t == "null" {
		return ""
	}
	if len(t) > 128 {
		t = t[:128]
	}
	return t
}

func jsonString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return ""
	}
	return s
}

func redact(secret, s string) string {
	if secret == "" || s == "" || !strings.Contains(s, secret) {
		return s
	}
	return strings.ReplaceAll(s, secret, "redacted")
}

func redactWrap(secret string, err error) error {
	if err == nil {
		return nil
	}
	msg := redact(secret, err.Error())
	if msg == err.Error() {
		return fmt.Errorf("funpay: do: %w", err)
	}
	switch {
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("funpay: do: %s: %w", msg, context.Canceled)
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("funpay: do: %s: %w", msg, context.DeadlineExceeded)
	default:
		return fmt.Errorf("funpay: do: %s", msg)
	}
}

func wrapParse(secret string, err error) error {
	return fmt.Errorf("%w: %s", ErrParse, redact(secret, err.Error()))
}
