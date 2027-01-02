// Package njalla is a small client for the Njalla JSON-RPC API
// (https://njal.la/api/).
package njalla

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// DefaultEndpoint is Njalla's API endpoint.
const DefaultEndpoint = "https://njal.la/api/1/"

// OnionEndpoint is the same API on Njalla's onion service, as announced in
// the Onion-Location header of https://njal.la/. Reach it through Tor, with
// HTTPS_PROXY=socks5h://127.0.0.1:9050.
const OnionEndpoint = "https://njallalafimoej5i4eg7vlnqjvmb6zhdh27qxcatdn647jtwwwui3nad.onion/api/1/"

// CheckProxy returns an error when endpoint is an onion address that proxy
// would not send through a proxy. Without one, the onion name would be looked
// up in ordinary DNS before failing, which tells the resolver, and anyone
// watching the network, that Njalla's onion service is in use. proxy is
// normally http.ProxyFromEnvironment, which the default transport uses too.
func CheckProxy(endpoint string, proxy func(*http.Request) (*url.URL, error)) error {
	u, err := url.Parse(endpoint)
	if err != nil {
		return fmt.Errorf("invalid endpoint: %w", err)
	}
	if !strings.HasSuffix(strings.ToLower(u.Hostname()), ".onion") {
		return nil
	}
	p, err := proxy(&http.Request{Method: http.MethodPost, URL: u, Header: http.Header{}})
	if err != nil {
		return fmt.Errorf("finding the proxy for %s: %w", u.Host, err)
	}
	if p == nil {
		env := "HTTPS_PROXY"
		if u.Scheme == "http" {
			env = "HTTP_PROXY"
		}
		return fmt.Errorf("the endpoint is an onion address, but no proxy is set for it, so it can't be reached "+
			"and its name would be looked up in ordinary DNS. Set %s to Tor's SOCKS port, for example "+
			"%s=socks5h://127.0.0.1:9050, and leave .onion out of NO_PROXY. ALL_PROXY is not read", env, env)
	}
	return nil
}

// Client calls the Njalla API with a token.
type Client struct {
	endpoint   string
	token      string
	http       *http.Client
	userAgent  string
	maxRetries int
	nextID     atomic.Uint64
}

// Option configures a Client.
type Option func(*Client)

// WithEndpoint overrides the API endpoint, for example to point at a test server.
func WithEndpoint(endpoint string) Option { return func(c *Client) { c.endpoint = endpoint } }

// callTimeout is how long one call may take. Some calls wait for the
// registry: edit-domain when name servers change, and the ones that change
// glue records. That usually takes a few seconds, but more than a minute was
// seen for edit-domain on 2026-12-23 and for add-glue on 2027-01-02. Giving
// up too early is worse than waiting: Njalla had added the glue record, but
// the provider reported an error and left it out of the state.
func callTimeout(method string) time.Duration {
	switch method {
	case "edit-domain", "add-glue", "edit-glue", "remove-glue":
		return 3 * time.Minute
	}
	return 60 * time.Second
}

// WithHTTPClient sets the HTTP client used for requests. Call sets its own
// time limit per method, so the client needs none.
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.http = h } }

// WithUserAgent sets the User-Agent header.
func WithUserAgent(ua string) Option { return func(c *Client) { c.userAgent = ua } }

// New returns a client that authenticates with the given API token.
func New(token string, opts ...Option) *Client {
	c := &Client{
		endpoint:   DefaultEndpoint,
		token:      token,
		http:       &http.Client{},
		userAgent:  "terraform-provider-njalla",
		maxRetries: 4,
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Error is an error returned by the API.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	if e.Code == 0 {
		return "njalla API error: " + e.Message
	}
	return fmt.Sprintf("njalla API error %d: %s", e.Code, e.Message)
}

// UnmarshalJSON also takes an error that is a plain string, without a
// code, which Njalla sometimes sends: it did after a slow edit-domain.
func (e *Error) UnmarshalJSON(b []byte) error {
	var msg string
	if json.Unmarshal(b, &msg) == nil {
		*e = Error{Message: msg}
		return nil
	}
	type plain Error
	return json.Unmarshal(b, (*plain)(e))
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
	ID      string `json:"id"`
}

type rpcResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *Error          `json:"error"`
}

// Call runs one API method. params is encoded as JSON; the result, if any, is
// decoded into result.
//
// Only HTTP 429 and 503 are retried: those mean the request was not handled,
// so retrying a call such as add-record can't create a duplicate.
func (c *Client) Call(ctx context.Context, method string, params, result any) error {
	if params == nil {
		params = struct{}{}
	}
	body, err := json.Marshal(rpcRequest{
		JSONRPC: "2.0",
		Method:  method,
		Params:  params,
		ID:      strconv.FormatUint(c.nextID.Add(1), 10),
	})
	if err != nil {
		return fmt.Errorf("encoding %s request: %w", method, err)
	}

	ctx, cancel := context.WithTimeout(ctx, callTimeout(method))
	defer cancel()

	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
		if err != nil {
			return fmt.Errorf("building %s request: %w", method, err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", "Njalla "+c.token)
		req.Header.Set("User-Agent", c.userAgent)

		resp, err := c.http.Do(req)
		if err != nil {
			return fmt.Errorf("calling %s: %w", method, err)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
		resp.Body.Close()
		if err != nil {
			return fmt.Errorf("reading %s response: %w", method, err)
		}

		if (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable) && attempt < c.maxRetries {
			wait := time.Duration(1<<attempt) * time.Second
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(wait):
			}
			continue
		}

		var r rpcResponse
		if jerr := json.Unmarshal(data, &r); jerr != nil {
			if resp.StatusCode != http.StatusOK {
				return fmt.Errorf("calling %s: HTTP %d: %s", method, resp.StatusCode, truncate(data))
			}
			return fmt.Errorf("decoding %s response: %w", method, jerr)
		}
		if r.Error != nil {
			return fmt.Errorf("calling %s: %w", method, r.Error)
		}
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("calling %s: HTTP %d: %s", method, resp.StatusCode, truncate(data))
		}
		if result != nil && len(r.Result) > 0 && string(r.Result) != "null" {
			if err := json.Unmarshal(r.Result, result); err != nil {
				return fmt.Errorf("decoding %s result: %w", method, err)
			}
		}
		return nil
	}
}

func truncate(b []byte) string {
	const max = 300
	if len(b) > max {
		return string(b[:max]) + "..."
	}
	return string(b)
}
