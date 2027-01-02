package provider

import (
	"context"
	"net/netip"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
)

// Njalla stores record values as typed: with or without a trailing dot, with
// or without quotes around TXT values. To DNS these are the same; to
// OpenTofu they are different strings. Comparing normalised values lets a
// refresh or an import of a working record end in an empty plan.

// hostnameTypes are record types whose content is a host name.
var hostnameTypes = map[string]bool{
	"CNAME": true, "ANAME": true, "MX": true, "NS": true, "PTR": true, "SRV": true,
}

// normalizeContent returns the canonical form of a record's content.
func normalizeContent(recordType, v string) string {
	switch {
	case hostnameTypes[recordType]:
		return normalizeHostname(v)
	case recordType == "A" || recordType == "AAAA":
		if ip, err := netip.ParseAddr(strings.TrimSpace(v)); err == nil {
			return ip.String()
		}
	case recordType == "TXT":
		return unquoteTXT(v)
	}
	return v
}

// normalizeHostname lowercases a host name and drops the trailing dot.
func normalizeHostname(v string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(v), "."))
}

// normalizeHostnames returns the canonical form of a set of host names:
// normalised, sorted and without duplicates. It leaves v as it is.
func normalizeHostnames(v []string) []string {
	out := make([]string, len(v))
	for i := range v {
		out[i] = normalizeHostname(v[i])
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// sameHostname keeps the state's host name when the configured one only
// differs in case or a trailing dot. On a domain it goes before
// RequiresReplace, so another spelling doesn't replace the resource.
type sameHostname struct{}

func (sameHostname) Description(context.Context) string {
	return "Case and a trailing dot are ignored."
}

func (m sameHostname) MarkdownDescription(ctx context.Context) string { return m.Description(ctx) }

func (sameHostname) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.StateValue.IsNull() || req.PlanValue.IsNull() || req.PlanValue.IsUnknown() {
		return
	}
	if normalizeHostname(req.PlanValue.ValueString()) == normalizeHostname(req.StateValue.ValueString()) {
		resp.PlanValue = req.StateValue
	}
}

// normalizeName treats "", "@" and the apex the same, and ignores case and
// a trailing dot.
func normalizeName(v string) string {
	v = normalizeHostname(v)
	if v == "" {
		return "@"
	}
	return v
}

// unquoteTXT turns `"v=spf1 -all"` into `v=spf1 -all`. A value split into
// several quoted strings, as long DKIM keys often are, is joined:
// `"abc" "def"` becomes `abcdef`. Anything that isn't a clean sequence of
// quoted strings is returned unchanged.
func unquoteTXT(v string) string {
	s := strings.TrimSpace(v)
	if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
		return v
	}
	var out strings.Builder
	for i := 0; i < len(s); {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i == len(s) {
			break
		}
		if s[i] != '"' {
			return v
		}
		i++
		closed := false
		for i < len(s) {
			c := s[i]
			if c == '\\' && i+1 < len(s) {
				out.WriteByte(s[i+1])
				i += 2
				continue
			}
			i++
			if c == '"' {
				closed = true
				break
			}
			out.WriteByte(c)
		}
		if !closed {
			return v
		}
	}
	return out.String()
}
