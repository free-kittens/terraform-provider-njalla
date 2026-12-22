package njalla_test

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
	"github.com/free-kittens/terraform-provider-njalla/internal/njalla/njallatest"
)

func TestCheckProxy(t *testing.T) {
	socks := func(*http.Request) (*url.URL, error) { return url.Parse("socks5h://127.0.0.1:9050") }
	none := func(*http.Request) (*url.URL, error) { return nil, nil }

	for _, tc := range []struct {
		name     string
		endpoint string
		proxy    func(*http.Request) (*url.URL, error)
		wantErr  string
	}{
		{"default endpoint without proxy", njalla.DefaultEndpoint, none, ""},
		{"onion endpoint through a proxy", njalla.OnionEndpoint, socks, ""},
		{"onion endpoint without proxy", njalla.OnionEndpoint, none, "HTTPS_PROXY=socks5h://127.0.0.1:9050"},
		{"plain http onion without proxy", "http://example.onion/", none, "HTTP_PROXY=socks5h://"},
		{"upper case onion without proxy", "https://EXAMPLE.ONION:443/api/1/", none, "no proxy is set"},
		{"invalid endpoint", "https://exa mple.onion/", none, "invalid endpoint"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := njalla.CheckProxy(tc.endpoint, tc.proxy)
			switch {
			case tc.wantErr == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
				t.Fatalf("got %v, want an error containing %q", err, tc.wantErr)
			}
		})
	}
}

// TestOnionThroughSOCKS calls the fake API by an onion name through a SOCKS5
// proxy, as the provider does through Tor: the proxy must get the name, since
// it can't be looked up locally.
func TestOnionThroughSOCKS(t *testing.T) {
	fake := njallatest.NewServer(t, "test-token", "example.test")
	host := strings.TrimPrefix(fake.URL, "http://")
	proxy := njallatest.NewSOCKS5(t, map[string]string{"njalla-test.onion:80": host})

	for _, scheme := range []string{"socks5", "socks5h"} {
		t.Run(scheme, func(t *testing.T) {
			proxyURL, _ := url.Parse(scheme + "://" + proxy.Addr)
			c := njalla.New(fake.Token,
				njalla.WithEndpoint("http://njalla-test.onion/"),
				njalla.WithHTTPClient(&http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}}))
			if _, err := c.ListRecords(context.Background(), "example.test"); err != nil {
				t.Fatal(err)
			}
		})
	}
	if got, want := proxy.Asked(), []string{"njalla-test.onion:80", "njalla-test.onion:80"}; !slices.Equal(got, want) {
		t.Fatalf("proxy was asked for %v, want %v", got, want)
	}
}
