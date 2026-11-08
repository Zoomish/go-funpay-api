package funpay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
)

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
