package njalla_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
	"github.com/free-kittens/terraform-provider-njalla/internal/njalla/njallatest"
)

func TestRecordLifecycle(t *testing.T) {
	ctx := context.Background()
	srv := njallatest.NewServer(t, "secret", "example.test")
	c := srv.Client()

	prio := int64(10)
	added, err := c.AddRecord(ctx, njalla.Record{Domain: "example.test", Type: "MX", Name: "@", Content: "mail.example.test", Prio: &prio})
	if err != nil {
		t.Fatal(err)
	}
	if added.ID == "" {
		t.Fatal("no id")
	}
	if added.TTL == nil || *added.TTL != njallatest.DefaultTTL {
		t.Fatalf("ttl = %v, want default", added.TTL)
	}

	added.Content = "mx.example.test"
	edited, err := c.EditRecord(ctx, added)
	if err != nil {
		t.Fatal(err)
	}
	if edited.ID != added.ID {
		t.Fatalf("id changed: %q -> %q", added.ID, edited.ID)
	}

	got, err := c.GetRecord(ctx, "example.test", added.ID)
	if err != nil || got == nil {
		t.Fatalf("GetRecord: %v, %v", got, err)
	}
	if got.Content != "mx.example.test" || got.Prio == nil || *got.Prio != 10 {
		t.Fatalf("unexpected record %+v", got)
	}

	if err := c.RemoveRecord(ctx, "example.test", added.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.GetRecord(ctx, "example.test", added.ID); got != nil {
		t.Fatal("record still there")
	}
}

func TestWrongTokenIsAnAPIError(t *testing.T) {
	srv := njallatest.NewServer(t, "secret", "example.test")
	c := njalla.New("wrong", njalla.WithEndpoint(srv.URL))
	_, err := c.ListRecords(context.Background(), "example.test")
	var apiErr *njalla.Error
	if !errors.As(err, &apiErr) || apiErr.Code != 403 {
		t.Fatalf("err = %v, want API error 403", err)
	}
}

func TestDecodeFlexibleTypes(t *testing.T) {
	for _, in := range []string{
		`{"id": 123, "type": "mx", "name": "@", "ttl": 300, "prio": 0}`,
		`{"id": "123", "type": "MX", "name": "@", "ttl": "300", "prio": "0"}`,
	} {
		var r njalla.Record
		if err := json.Unmarshal([]byte(in), &r); err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if r.ID != "123" || r.Type != "MX" || r.TTL == nil || *r.TTL != 300 || r.Prio == nil || *r.Prio != 0 {
			t.Fatalf("%s: got %+v", in, r)
		}
	}
	var r njalla.Record
	if err := json.Unmarshal([]byte(`{"id": 1, "type": "A", "name": "x", "prio": null, "weight": ""}`), &r); err != nil {
		t.Fatal(err)
	}
	if r.Prio != nil || r.Weight != nil {
		t.Fatalf("null and empty should be unset, got %+v", r)
	}
}

func TestRetriesRateLimit(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","result":{"records":[]},"id":"1"}`))
	}))
	defer srv.Close()

	c := njalla.New("t", njalla.WithEndpoint(srv.URL))
	if _, err := c.ListRecords(context.Background(), "example.test"); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2", calls.Load())
	}
}

// Njalla sometimes sends the error as a plain string. Its text must reach
// the user instead of a decoding error.
func TestErrorAsString(t *testing.T) {
	for body, want := range map[string]string{
		`{"jsonrpc":"2.0","error":"Something went wrong.","id":"1"}`:                     "njalla API error: Something went wrong.",
		`{"jsonrpc":"2.0","error":{"code":403,"message":"Permission denied."},"id":"1"}`: "njalla API error 403: Permission denied.",
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(body))
		}))
		_, err := njalla.New("t", njalla.WithEndpoint(srv.URL)).ListRecords(context.Background(), "example.test")
		srv.Close()
		var apiErr *njalla.Error
		if !errors.As(err, &apiErr) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want an *njalla.Error containing %q", body, err, want)
		}
	}
}
