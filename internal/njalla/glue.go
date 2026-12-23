package njalla

import (
	"context"
	"encoding/json"
	"errors"
)

// Glue is a glue record: the addresses the registry publishes for a name
// server inside the domain, such as ns1.example.com. Njalla identifies them
// by name, stored exactly as sent, and doesn't create DNS records for them.
type Glue struct {
	Name     string `json:"name"`
	Address4 string `json:"address4,omitempty"`
	Address6 string `json:"address6,omitempty"`
}

// UnmarshalJSON reads null addresses, as list-glue sends them, as "".
func (g *Glue) UnmarshalJSON(b []byte) error {
	var w struct {
		Name     string  `json:"name"`
		Address4 *string `json:"address4"`
		Address6 *string `json:"address6"`
	}
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	*g = Glue{Name: w.Name}
	if w.Address4 != nil {
		g.Address4 = *w.Address4
	}
	if w.Address6 != nil {
		g.Address6 = *w.Address6
	}
	return nil
}

type glueParams struct {
	Domain string `json:"domain"`
	Glue
}

// ListGlue returns a domain's glue records.
func (c *Client) ListGlue(ctx context.Context, domain string) ([]Glue, error) {
	var res struct {
		Glue []Glue `json:"glue"`
	}
	if err := c.Call(ctx, "list-glue", map[string]string{"domain": domain}, &res); err != nil {
		return nil, err
	}
	return res.Glue, nil
}

// GetGlue returns the glue record with exactly this name, or nil.
func (c *Client) GetGlue(ctx context.Context, domain, name string) (*Glue, error) {
	list, err := c.ListGlue(ctx, domain)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].Name == name {
			return &list[i], nil
		}
	}
	return nil, nil
}

// AddGlue adds a glue record. Njalla overwrites an existing record with
// the same name without saying so; callers that mustn't do that check
// with GetGlue first.
func (c *Client) AddGlue(ctx context.Context, domain string, g Glue) error {
	return c.Call(ctx, "add-glue", glueParams{domain, g}, nil)
}

// EditGlue replaces both addresses of a glue record: an address left
// empty is removed.
func (c *Client) EditGlue(ctx context.Context, domain string, g Glue) error {
	return c.Call(ctx, "edit-glue", glueParams{domain, g}, nil)
}

// RemoveGlue deletes a glue record by its exact name.
func (c *Client) RemoveGlue(ctx context.Context, domain, name string) error {
	return c.Call(ctx, "remove-glue", map[string]string{"domain": domain, "name": name}, nil)
}

// IsNotFound reports whether Njalla answered 404, as edit-glue and
// remove-glue do for a name they don't have.
func IsNotFound(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == 404
}
