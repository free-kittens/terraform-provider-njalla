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
	"strconv"
	"sync/atomic"
	"time"
)

// DefaultEndpoint is Njalla's API endpoint.
const DefaultEndpoint = "https://njal.la/api/1/"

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

// WithHTTPClient sets the HTTP client used for requests.
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.http = h } }

// WithUserAgent sets the User-Agent header.
func WithUserAgent(ua string) Option { return func(c *Client) { c.userAgent = ua } }

// New returns a client that authenticates with the given API token.
func New(token string, opts ...Option) *Client {
	c := &Client{
		endpoint:   DefaultEndpoint,
		token:      token,
		http:       &http.Client{Timeout: 60 * time.Second},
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

func (e *Error) Error() string { return fmt.Sprintf("njalla API error %d: %s", e.Code, e.Message) }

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
