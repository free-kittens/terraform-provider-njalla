package njalla

import "context"

// VPN is a Njalla VPN client. WireGuard is the client's WireGuard
// configuration as get-vpn returns it; with keys Njalla generated, it holds
// the private key, so it must be treated as a secret. list-vpns leaves it
// out.
type VPN struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Expiry    string `json:"expiry,omitempty"`
	Autorenew bool   `json:"autorenew"`
	Status    string `json:"status,omitempty"`
	WireGuard string `json:"wireguard,omitempty"`
}

// VPNChanges is what edit-vpn changes. A nil field is left out. PublicKey
// set to an empty string sends null, which has Njalla generate new keys.
type VPNChanges struct {
	Name      *string
	Autorenew *bool
	PublicKey *string
}

// ListVPNs returns the account's VPNs, without their configuration.
func (c *Client) ListVPNs(ctx context.Context) ([]VPN, error) {
	var res struct {
		VPNs []VPN `json:"vpns"`
	}
	if err := c.Call(ctx, "list-vpns", struct{}{}, &res); err != nil {
		return nil, err
	}
	return res.VPNs, nil
}

// GetVPN returns a VPN with its WireGuard configuration.
func (c *Client) GetVPN(ctx context.Context, id string) (*VPN, error) {
	var v VPN
	if err := c.Call(ctx, "get-vpn", map[string]string{"id": id}, &v); err != nil {
		return nil, err
	}
	return &v, nil
}

// AddVPN buys a VPN from the account's wallet and returns its id.
func (c *Client) AddVPN(ctx context.Context, name string, autorenew bool) (string, error) {
	var res struct {
		ID string `json:"id"`
	}
	err := c.Call(ctx, "add-vpn", map[string]any{"name": name, "autorenew": autorenew}, &res)
	return res.ID, err
}

// EditVPN changes a VPN's name, autorenew or WireGuard public key.
func (c *Client) EditVPN(ctx context.Context, id string, ch VPNChanges) error {
	p := map[string]any{"id": id}
	if ch.Name != nil {
		p["name"] = *ch.Name
	}
	if ch.Autorenew != nil {
		p["autorenew"] = *ch.Autorenew
	}
	if ch.PublicKey != nil {
		if *ch.PublicKey == "" {
			p["publickey"] = nil
		} else {
			p["publickey"] = *ch.PublicKey
		}
	}
	return c.Call(ctx, "edit-vpn", p, nil)
}

// RemoveVPN deletes a VPN.
func (c *Client) RemoveVPN(ctx context.Context, id string) error {
	return c.Call(ctx, "remove-vpn", map[string]string{"id": id}, nil)
}
