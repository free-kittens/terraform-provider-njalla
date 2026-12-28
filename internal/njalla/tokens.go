package njalla

import (
	"context"
	"errors"
	"strings"
)

// Token is a Njalla API token. Key is the secret itself, and also how
// Njalla identifies the token. A limit that isn't set is nil: that token
// may use every method, domain, server, record prefix or type, from
// anywhere.
//
// What the API did on 2026-12-28: add-token returns the whole new token,
// key included. edit-token changes only the fields it is sent, and an empty
// list removes that limit. Both drop limits they don't recognise without an
// error: a domain or server that isn't in the account, an unknown method,
// an address that isn't one. When a limit loses all its entries that way,
// the token has no such limit at all, so callers must compare what was
// stored with what they asked for.
type Token struct {
	Key      string   `json:"key"`
	Comment  string   `json:"comment"`
	Created  string   `json:"created,omitempty"`
	From     []string `json:"from,omitempty"`
	Domains  []string `json:"allowed_domains,omitempty"`
	Servers  []string `json:"allowed_servers,omitempty"`
	Methods  []string `json:"allowed_methods,omitempty"`
	Prefixes []string `json:"allowed_prefixes,omitempty"`
	Types    []string `json:"allowed_types,omitempty"`
}

// TokenLimits is what add-token and edit-token set. For edit-token, a nil
// field is left as it is, and an empty, non-nil one removes the limit.
type TokenLimits struct {
	Comment  *string
	From     []string
	Domains  []string
	Servers  []string
	Methods  []string
	Prefixes []string
	Types    []string
}

func (l TokenLimits) params() map[string]any {
	p := map[string]any{}
	if l.Comment != nil {
		p["comment"] = *l.Comment
	}
	for k, v := range map[string][]string{
		"from": l.From, "allowed_domains": l.Domains, "allowed_servers": l.Servers,
		"allowed_methods": l.Methods, "allowed_prefixes": l.Prefixes, "allowed_types": l.Types,
	} {
		if v != nil {
			p[k] = v
		}
	}
	return p
}

// ListTokens returns every API token of the account, with its key. Never
// log or print the result.
func (c *Client) ListTokens(ctx context.Context) ([]Token, error) {
	var res struct {
		Tokens []Token `json:"tokens"`
	}
	if err := c.Call(ctx, "list-tokens", struct{}{}, &res); err != nil {
		return nil, err
	}
	return res.Tokens, nil
}

// GetToken returns the token with the key, or nil if there is none.
func (c *Client) GetToken(ctx context.Context, key string) (*Token, error) {
	list, err := c.ListTokens(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].Key == key {
			return &list[i], nil
		}
	}
	return nil, nil
}

// AddToken creates a token and returns it as Njalla stored it.
func (c *Client) AddToken(ctx context.Context, l TokenLimits) (*Token, error) {
	var t Token
	if err := c.Call(ctx, "add-token", l.params(), &t); err != nil {
		return nil, err
	}
	return &t, nil
}

// EditToken changes a token and returns it as Njalla stored it.
func (c *Client) EditToken(ctx context.Context, key string, l TokenLimits) (*Token, error) {
	p := l.params()
	p["key"] = key
	var t Token
	if err := c.Call(ctx, "edit-token", p, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

// RemoveToken deletes a token.
func (c *Client) RemoveToken(ctx context.Context, key string) error {
	return c.Call(ctx, "remove-token", map[string]string{"key": key}, nil)
}

// IsNoSuchToken reports whether the error is Njalla's answer for a key it
// doesn't have: 400 "No token with key: ...".
func IsNoSuchToken(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == 400 && strings.HasPrefix(e.Message, "No token with key")
}

// Methods are the API methods Njalla documented on 2026-12-28. A token may
// only be limited to these: Njalla drops any other name without an error,
// and a token whose method list ends up empty may call every method.
var Methods = []string{
	"add-token", "check-task", "edit-token", "list-tokens", "remove-token",
	"add-dnssec", "add-forward", "add-glue", "add-record", "edit-domain", "edit-glue", "edit-record",
	"find-domains", "get-domain", "get-tlds", "import-zone", "list-dnssec", "list-domains", "list-forwards",
	"list-glue", "list-logs", "list-records", "register-domain", "remove-dnssec", "remove-forward",
	"remove-glue", "remove-record", "renew-domain",
	"add-server", "add-traffic", "edit-server", "get-server", "list-server-images", "list-server-types",
	"list-servers", "list-traffic", "remove-server", "renew-server", "reset-server", "restart-server",
	"start-server", "stop-server",
	"delete-account", "login", "logout",
	"add-vpn", "edit-vpn", "get-vpn", "list-vpns", "remove-vpn", "renew-vpn", "reset-vpn",
	"add-payment", "get-balance", "get-payment", "list-transactions",
}
