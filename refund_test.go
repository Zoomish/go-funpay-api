package funpay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRefund(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path != "/en/orders/refund" {
			t.Errorf("path %s", r.URL.Path)
		}
		if r.Header.Get("X-Requested-With") != "XMLHttpRequest" {
			t.Errorf("xhr %q", r.Header.Get("X-Requested-With"))
		}
		body, _ := io.ReadAll(r.Body)
		form, err := url.ParseQuery(string(body))
		if err != nil {
			t.Errorf("form %v", err)
		}
		if len(form) != 2 || form.Get("id") != "ABCD1" || form.Get("csrf_token") != "csrf-test" {
			t.Errorf("form %v", form)
		}
		_, _ = io.WriteString(w, `{}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{Locale: LocaleEN})
	c.setSession("csrf-test", 42)
	if err := c.Refund(context.Background(), "  #ABCD1  "); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits %d", hits.Load())
	}
}

func TestRefundJSON(t *testing.T) {
	t.Parallel()
	pages := []struct {
		body    string
		wantErr bool
		message string
	}{
		{body: `{}`},
		{body: `{"done":true}`},
		{body: `{"error":false}`},
		{body: `{"error":true,"msg":"нельзя"}`, wantErr: true, message: "нельзя"},
		{body: `ok`, wantErr: true},
		{body: ``, wantErr: true},
		{body: `<html></html>`, wantErr: true},
	}
	for _, page := range pages {
		name := page.body
		if name == "" {
			name = "empty"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				_, _ = io.WriteString(w, page.body)
			}))
			t.Cleanup(srv.Close)
			c := testClient(t, srv, Options{})
			c.setSession("csrf-test", 42)
			err := c.Refund(context.Background(), "ABCD1")
			if page.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				if page.message != "" {
					var api *APIError
					if !errors.As(err, &api) || api.Message != page.message {
						t.Fatalf("got %v", err)
					}
				}
				if !errors.Is(err, ErrParse) && page.message == "" {
					t.Fatalf("got %v", err)
				}
				if hits.Load() != 1 {
					t.Fatalf("hits %d", hits.Load())
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRefundNoRetry(t *testing.T) {
	t.Parallel()
	var posts atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("POST /orders/refund", func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		http.Redirect(w, r, "/account/login", http.StatusFound)
	})
	mux.HandleFunc("GET /account/login", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf-test", 42)
	err := c.Refund(context.Background(), "ABCD1")
	if !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("got %v", err)
	}
	if posts.Load() != 1 {
		t.Fatalf("posts %d", posts.Load())
	}

	var hits atomic.Int32
	limited := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(limited.Close)
	limitedClient := testClient(t, limited, Options{})
	limitedClient.setSession("csrf-test", 42)
	sl := &recordSleep{}
	limitedClient.sleep = sl
	err = limitedClient.Refund(context.Background(), "ABCD1")
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("got %v", err)
	}
	if hits.Load() != 1 || len(sl.durations()) != 0 {
		t.Fatalf("hits %d sleeps %v", hits.Load(), sl.durations())
	}
}

func TestRefundOrderIDDoesNotConnect(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	hc := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		hits.Add(1)
		return nil, errors.New("called")
	})}
	c, err := New(Options{GoldenKey: "k", UserAgent: "ua", HTTPClient: hc})
	if err != nil {
		t.Fatal(err)
	}
	if err = c.Refund(context.Background(), "  "); err == nil {
		t.Fatal("empty")
	}
	if err = c.Refund(context.Background(), "#"); err == nil {
		t.Fatal("hash")
	}
	if err = c.Refund(context.Background(), "  #  "); err == nil {
		t.Fatal("spaced hash")
	}
	if err = c.Refund(context.Background(), "ABCD1"); !errors.Is(err, ErrSession) {
		t.Fatalf("session %v", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("hits %d", hits.Load())
	}
}

func TestRefundHidesGoldenKey(t *testing.T) {
	t.Parallel()
	const key = "super-secret-key"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"error":true,"msg":"leak `+key+`"}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{GoldenKey: key})
	c.setSession("csrf-test", 42)
	err := c.Refund(context.Background(), "ABCD1")
	if err == nil || strings.Contains(err.Error(), key) {
		t.Fatalf("got %v", err)
	}
}

func TestConfirm(t *testing.T) {
	t.Parallel()
	var posts atomic.Int32
	const page = `<form action="/orders/complete" method="post" class="form-ajax-simple"><input name="csrf_token" value="from-page"><input name="id" value="BV3UAHKV"></form>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			if r.URL.Path != "/orders/BV3UAHKV/" {
				t.Errorf("get %s", r.URL.Path)
			}
			_, _ = io.WriteString(w, page)
			return
		}
		posts.Add(1)
		if r.URL.Path != "/orders/complete" || r.Header.Get("X-Requested-With") != "XMLHttpRequest" {
			t.Errorf("request %s %s", r.URL.Path, r.Header.Get("X-Requested-With"))
		}
		body, _ := io.ReadAll(r.Body)
		form, err := url.ParseQuery(string(body))
		if err != nil || form.Get("id") != "BV3UAHKV" || form.Get("csrf_token") != "from-page" {
			t.Errorf("form %v %s", err, body)
		}
		_, _ = io.WriteString(w, `{"error":false,"url":"/orders/BV3UAHKV/"}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	if err := c.Confirm(context.Background(), ""); err == nil || !errors.Is(err, ErrArgument) {
		t.Fatalf("empty %v", err)
	}
	if posts.Load() != 0 {
		t.Fatalf("posts %d", posts.Load())
	}
	if err := c.Confirm(context.Background(), "#BV3UAHKV"); err != nil {
		t.Fatal(err)
	}
	if posts.Load() != 1 {
		t.Fatalf("posts %d", posts.Load())
	}
	closed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, `<p>закрыт</p>`)
			return
		}
		t.Errorf("post %s", r.URL.Path)
	}))
	t.Cleanup(closed.Close)
	gone := testClient(t, closed, Options{})
	if err := gone.Confirm(context.Background(), "BV3UAHKV"); !errors.Is(err, ErrParse) {
		t.Fatalf("%v", err)
	}
}
