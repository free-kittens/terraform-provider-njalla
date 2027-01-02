package njalla_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Calls that wait for the registry get more time than the others: Njalla
// took more than a minute for add-glue on 2027-01-02. The test reads the
// deadline of each request instead of waiting for it.
func TestCallTimeLimit(t *testing.T) {
	var left time.Duration
	c := njalla.New("secret", njalla.WithHTTPClient(&http.Client{Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
		d, ok := r.Context().Deadline()
		if !ok {
			t.Error("the request has no deadline")
		}
		left = time.Until(d)
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"result":{}}`))}, nil
	})}))
	ctx, g := context.Background(), njalla.Glue{Name: "ns1", Address4: "192.0.2.1"}
	for _, tc := range []struct {
		method string
		want   time.Duration
		call   func() error
	}{
		{"add-glue", 3 * time.Minute, func() error { return c.AddGlue(ctx, "example.test", g) }},
		{"edit-glue", 3 * time.Minute, func() error { return c.EditGlue(ctx, "example.test", g) }},
		{"remove-glue", 3 * time.Minute, func() error { return c.RemoveGlue(ctx, "example.test", "ns1") }},
		{"edit-domain", 3 * time.Minute, func() error { return c.Call(ctx, "edit-domain", nil, nil) }},
		{"list-glue", time.Minute, func() error { _, err := c.ListGlue(ctx, "example.test"); return err }},
	} {
		if err := tc.call(); err != nil {
			t.Fatalf("%s: %v", tc.method, err)
		}
		if left > tc.want || left < tc.want-10*time.Second {
			t.Errorf("%s may take %s, want %s", tc.method, left.Round(time.Second), tc.want)
		}
	}
}
