package njalla

import (
	"context"
	"strings"
)

// Forward is an email forward. Njalla returns From as a full address, and
// keeps one forward per From: adding another replaces its target. Forwards
// need mail forwarding to be on, and turning it off deletes them.
type Forward struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// LocalPart returns From without the domain: "info" for "info@example.com".
func (f Forward) LocalPart() string {
	if i := strings.LastIndex(f.From, "@"); i >= 0 {
		return f.From[:i]
	}
	return f.From
}

// ListForwards returns a domain's email forwards.
func (c *Client) ListForwards(ctx context.Context, domain string) ([]Forward, error) {
	var res struct {
		Forwards []Forward `json:"forwards"`
	}
	if err := c.Call(ctx, "list-forwards", map[string]string{"domain": domain}, &res); err != nil {
		return nil, err
	}
	return res.Forwards, nil
}

// GetForward returns the forward for a local part, matched exactly, or nil.
func (c *Client) GetForward(ctx context.Context, domain, local string) (*Forward, error) {
	list, err := c.ListForwards(ctx, domain)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].LocalPart() == local {
			return &list[i], nil
		}
	}
	return nil, nil
}

// AddForward forwards mail for local@domain to to, replacing the local
// part's current forward if it has one. Njalla appends the domain to an
// address without one, to as well, so to should be a full address.
func (c *Client) AddForward(ctx context.Context, domain, local, to string) (Forward, error) {
	var f Forward
	err := c.Call(ctx, "add-forward", map[string]string{"domain": domain, "from": local, "to": to}, &f)
	return f, err
}

// RemoveForward deletes a forward. Njalla only removes an exact match of
// from and to, case included, and doesn't say when nothing matched.
func (c *Client) RemoveForward(ctx context.Context, domain, local, to string) error {
	return c.Call(ctx, "remove-forward", map[string]string{"domain": domain, "from": local, "to": to}, nil)
}
