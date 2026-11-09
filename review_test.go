package funpay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestReviewArgument(t *testing.T) {
	t.Parallel()
	c, err := New(Options{GoldenKey: "k", UserAgent: "ua"})
	if err != nil {
		t.Fatal(err)
	}
	if err = c.Review(context.Background(), "", "text", 5); !errors.Is(err, ErrArgument) {
		t.Fatalf("id %v", err)
	}
	if err = c.Review(context.Background(), "A", "  ", 5); !errors.Is(err, ErrArgument) {
		t.Fatalf("text %v", err)
	}
	if err = c.Review(context.Background(), "A", "text", 0); !errors.Is(err, ErrArgument) {
		t.Fatalf("rating %v", err)
	}
}

func TestReviewStatus(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		body string
		api  bool
	}{
		{name: "json", body: `{"error":"нет"}`, api: true},
		{name: "html", body: `<html>`, api: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, tt.body)
			}))
			t.Cleanup(srv.Close)
			c := testClient(t, srv, Options{})
			c.setSession("csrf", 7)
			err := c.Review(context.Background(), "AB", "text", 5)
			if tt.api {
				var api *APIError
				if !errors.As(err, &api) || api.Message != "нет" {
					t.Fatalf("review %v", err)
				}
			} else {
				var status *StatusError
				if !errors.As(err, &status) {
					t.Fatalf("review %v", err)
				}
			}
			if hits.Load() != 1 {
				t.Fatalf("hits %d", hits.Load())
			}
		})
	}
}

func TestReviewPostsOrder(t *testing.T) {
	t.Parallel()
	var path, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		_, _ = io.WriteString(w, `{"error":false}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.setSession("csrf", 7)
	if err := c.Review(context.Background(), "#AB", "thanks", 5); err != nil || path != "/orders/review" || !strings.Contains(body, "orderId=AB") {
		t.Fatalf("review %v %s %s", err, path, body)
	}
}

func TestDeleteReview(t *testing.T) {
	t.Parallel()
	var (
		path string
		body string
		hits int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		path = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		_, _ = io.WriteString(w, `{"error":null}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	if err := c.DeleteReview(context.Background(), "  "); !errors.Is(err, ErrArgument) || hits != 0 {
		t.Fatalf("arg %v hits %d", err, hits)
	}
	c.setSession("csrf-test", 42)
	if err := c.DeleteReview(context.Background(), "#EEFNJGR2"); err != nil {
		t.Fatal(err)
	}
	if hits != 1 || path != "/orders/reviewDelete" || !strings.Contains(body, "authorId=42") || !strings.Contains(body, "orderId=EEFNJGR2") || !strings.Contains(body, "csrf_token=csrf-test") || strings.Contains(body, "rating=") {
		t.Fatalf("path %s body %s hits %d", path, body, hits)
	}
}

func TestReplyReview(t *testing.T) {
	t.Parallel()
	var (
		path string
		body string
		hits int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		path = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		_, _ = io.WriteString(w, `{"error":false}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	if err := c.ReplyReview(context.Background(), "AB", "  "); !errors.Is(err, ErrArgument) || hits != 0 {
		t.Fatalf("text %v hits %d", err, hits)
	}
	c.setSession("csrf-test", 42)
	if err := c.ReplyReview(context.Background(), "#AB", "спасибо"); err != nil {
		t.Fatal(err)
	}
	if hits != 1 || path != "/orders/review" || !strings.Contains(body, "authorId=42") || !strings.Contains(body, "orderId=AB") || !strings.Contains(body, "text=") || strings.Contains(body, "rating=") {
		t.Fatalf("path %s body %s hits %d", path, body, hits)
	}
}
