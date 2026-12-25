package njalla

import (
	"context"
	"fmt"
)

// Domain is what get-domain returns about a domain in the account. Njalla
// leaves fields out that don't apply, for example locked on TLDs that can't
// be locked, so the booleans that can be missing are pointers. The whois
// contacts Njalla also returns are left out on purpose.
type Domain struct {
	Name           string `json:"name"`
	Status         string `json:"status"`
	Expiry         string `json:"expiry"`
	Autorenew      *bool  `json:"autorenew,omitempty"`
	Locked         *bool  `json:"locked,omitempty"`
	MailForwarding *bool  `json:"mailforwarding,omitempty"`
	DNSSECEnabled  *bool  `json:"dnssec_enabled,omitempty"`
	DNSSECType     string `json:"dnssec_type"`
	MaxNameservers *int64 `json:"max_nameservers,omitempty"`
	MaxStaticPages *int64 `json:"max_static_pages,omitempty"`
}

// DomainSummary is one entry of list-domains.
type DomainSummary struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	Expiry    string `json:"expiry"`
	Autorenew *bool  `json:"autorenew,omitempty"`
}

// GetDomain returns one domain of the account.
func (c *Client) GetDomain(ctx context.Context, name string) (Domain, error) {
	var d Domain
	if err := c.Call(ctx, "get-domain", map[string]string{"domain": name}, &d); err != nil {
		return Domain{}, err
	}
	if d.Name == "" {
		return Domain{}, fmt.Errorf("get-domain returned no domain name")
	}
	return d, nil
}

// ListDomains returns the domains the token can see.
func (c *Client) ListDomains(ctx context.Context) ([]DomainSummary, error) {
	var res struct {
		Domains []DomainSummary `json:"domains"`
	}
	if err := c.Call(ctx, "list-domains", nil, &res); err != nil {
		return nil, err
	}
	return res.Domains, nil
}

// DomainChanges are the settings edit-domain changes. A nil field is not
// sent and stays as it is. Nameservers is write-only at Njalla: no method
// returns it. An empty list means Njalla's own name servers.
type DomainChanges struct {
	MailForwarding *bool     `json:"mailforwarding,omitempty"`
	DNSSEC         *bool     `json:"dnssec,omitempty"`
	Lock           *bool     `json:"lock,omitempty"`
	Nameservers    *[]string `json:"nameservers,omitempty"`
}

// EditDomain changes a domain's settings and returns the domain as Njalla
// has it afterwards.
//
// Njalla ignores keys it doesn't know and treats any non-empty value as
// true, so the fields are typed to send only real booleans. Turning mail
// forwarding on replaces the domain's MX records on @ and its A record on
// mail with Njalla's own, and turning it off removes those.
func (c *Client) EditDomain(ctx context.Context, name string, ch DomainChanges) (Domain, error) {
	params := struct {
		Domain string `json:"domain"`
		DomainChanges
	}{name, ch}
	var d Domain
	if err := c.Call(ctx, "edit-domain", params, &d); err != nil {
		return Domain{}, err
	}
	if d.Name == "" {
		return Domain{}, fmt.Errorf("edit-domain returned no domain name")
	}
	return d, nil
}
