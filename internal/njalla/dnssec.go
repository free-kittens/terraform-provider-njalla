package njalla

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// DNSSECRecord is a DS record (or, on TLDs that take key data, a DNSKEY)
// that Njalla submits to the registry. Njalla only accepts them for domains
// with custom name servers, and deletes them when the domain goes back to
// Njalla's own.
type DNSSECRecord struct {
	ID         string `json:"id,omitempty"`
	Algorithm  int64  `json:"algorithm"`
	Digest     string `json:"digest,omitempty"`
	DigestType int64  `json:"digest_type,omitempty"`
	KeyTag     int64  `json:"key_tag,omitempty"`
	PublicKey  string `json:"public_key,omitempty"`
}

// same reports whether two records carry the same data, ignoring ids.
func (r DNSSECRecord) same(o DNSSECRecord) bool {
	r.ID, o.ID = "", ""
	return r == o
}

// ErrDNSSECNotStored is returned when add-dnssec answers without error but
// the record isn't there afterwards. Njalla drops records it doesn't accept,
// such as a digest of the wrong length, without saying so.
var ErrDNSSECNotStored = errors.New("Njalla accepted the DNSSEC record but didn't store it")

// ListDNSSEC returns a domain's DNSSEC records.
func (c *Client) ListDNSSEC(ctx context.Context, domain string) ([]DNSSECRecord, error) {
	var res struct {
		DNSSEC []DNSSECRecord `json:"dnssec"`
	}
	if err := c.Call(ctx, "list-dnssec", map[string]string{"domain": domain}, &res); err != nil {
		return nil, err
	}
	return res.DNSSEC, nil
}

// AddDNSSEC adds a record and returns it with its id. add-dnssec returns
// nothing, and the same record can be added twice, so the new id is the one
// that wasn't listed before.
func (c *Client) AddDNSSEC(ctx context.Context, domain string, r DNSSECRecord) (DNSSECRecord, error) {
	before, err := c.ListDNSSEC(ctx, domain)
	if err != nil {
		return DNSSECRecord{}, err
	}
	r.ID = ""
	params := struct {
		Domain string `json:"domain"`
		DNSSECRecord
	}{domain, r}
	if err := c.Call(ctx, "add-dnssec", params, nil); err != nil {
		return DNSSECRecord{}, err
	}
	after, err := c.ListDNSSEC(ctx, domain)
	if err != nil {
		return DNSSECRecord{}, err
	}
	for _, a := range after {
		if a.same(r) && !slices.ContainsFunc(before, func(b DNSSECRecord) bool { return b.ID == a.ID }) {
			return a, nil
		}
	}
	return DNSSECRecord{}, fmt.Errorf("%w (domain %s)", ErrDNSSECNotStored, domain)
}

// RemoveDNSSEC deletes a record. Njalla doesn't complain about an id it
// doesn't have.
func (c *Client) RemoveDNSSEC(ctx context.Context, domain, id string) error {
	return c.Call(ctx, "remove-dnssec", map[string]string{"domain": domain, "id": id}, nil)
}

// IsPermissionDenied reports whether Njalla refused the call for the domain
// itself, as it does for the DNSSEC methods on a domain using Njalla's name
// servers. A token that doesn't allow a method gives a different message.
func IsPermissionDenied(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == 403 && e.Message == "Permission denied."
}
