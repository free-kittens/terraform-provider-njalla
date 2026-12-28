package njalla

import (
	"context"
	"strings"
)

// TLD is what Njalla charges for a top-level domain and what it supports.
// Njalla gives MinYears only where it isn't the usual 1; it is nil then.
type TLD struct {
	Price    float64 `json:"price"`
	MaxYears int64   `json:"max_years"`
	MinYears *int64  `json:"min_years,omitempty"`
	DNSSEC   bool    `json:"dnssec"`
}

// GetTLDs returns the top-level domains that can be registered at Njalla,
// keyed without the leading dot: "fyi", not ".fyi". On 2026-12-28 it didn't
// list .nu or .se, which Njalla does manage, so a domain's TLD can be
// missing here.
func (c *Client) GetTLDs(ctx context.Context) (map[string]TLD, error) {
	var res map[string]TLD
	if err := c.Call(ctx, "get-tlds", struct{}{}, &res); err != nil {
		return nil, err
	}
	out := make(map[string]TLD, len(res))
	for name, t := range res {
		out[strings.ToLower(strings.TrimPrefix(name, "."))] = t
	}
	return out, nil
}
