package funpay

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSendImage(t *testing.T) {
	t.Parallel()
	const png = "\x89PNG\r\n"
	var (
		upload string
		file   []byte
		form   string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/file/addChatImage":
			mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || !strings.HasPrefix(mediaType, "multipart/") {
				t.Errorf("content-type %s", r.Header.Get("Content-Type"))
			}
			reader := multipart.NewReader(r.Body, params["boundary"])
			part, err := reader.NextPart()
			if err != nil {
				t.Errorf("part %v", err)
				return
			}
			upload = part.FormName()
			file, _ = io.ReadAll(part)
			_, _ = io.WriteString(w, `{"fileId":15}`)
		default:
			raw, _ := io.ReadAll(r.Body)
			form = string(raw)
			_, _ = io.WriteString(w, `{"response":{"error":null},"objects":[{"type":"chat_bookmarks","data":{"html":"<div class=\"contact-list\"><a class=\"contact-item\" data-id=\"10\" data-node-msg=\"77\"></a></div>"}}]}`)
		}
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	if _, err := c.SendImage(context.Background(), 10, nil, nil); !errors.Is(err, ErrArgument) {
		t.Fatalf("empty %v", err)
	}
	if _, err := c.SendImage(context.Background(), 0, []byte(png), nil); !errors.Is(err, ErrArgument) {
		t.Fatalf("chat %v", err)
	}
	if _, err := c.SendImage(context.Background(), 10, []byte(png), nil); !errors.Is(err, ErrSession) {
		t.Fatalf("session %v", err)
	}
	c.setSession("csrf-test", 42)
	runner := NewRunner(c)
	got, err := c.SendImage(context.Background(), 10, []byte(png), runner)
	if err != nil {
		t.Fatal(err)
	}
	if upload != "file" || string(file) != png || got.ID != 77 || got.ChatID != 10 {
		t.Fatalf("upload %s file %q got %#v", upload, file, got)
	}
	values, err := url.ParseQuery(form)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Data struct {
			ImageID int64  `json:"image_id"`
			Content string `json:"content"`
		} `json:"data"`
	}
	if err = json.Unmarshal([]byte(values.Get("request")), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Data.ImageID != 15 || payload.Data.Content != "" || strings.Contains(form, png) {
		t.Fatalf("form %s", form)
	}
}

func TestSendImageStatus(t *testing.T) {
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
			_, err := c.SendImage(context.Background(), 10, []byte("png"), nil)
			if tt.api {
				var api *APIError
				if !errors.As(err, &api) || api.Message != "нет" {
					t.Fatalf("image %v", err)
				}
			} else {
				var status *StatusError
				if !errors.As(err, &status) {
					t.Fatalf("image %v", err)
				}
			}
			if hits.Load() != 1 {
				t.Fatalf("hits %d", hits.Load())
			}
		})
	}
}
