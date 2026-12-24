package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

var _ resource.ResourceWithMoveState = (*recordResource)(nil)

// sigheryTypes are the record resources of Sighery/njalla, the provider this
// one replaces. All of them have id, domain, name, ttl and content; MX also
// has priority. All are at schema version 0 (v0.10.0, 2022).
var sigheryTypes = setOf("A", "AAAA", "CAA", "CNAME", "MX", "NAPTR", "NS", "PTR", "TLSA", "TXT")

// MoveState lets a moved block turn a Sighery/njalla record into an
// njalla_record without touching the record at Njalla:
//
//	moved {
//	  from = njalla_record_mx.apex
//	  to   = njalla_record.mx
//	}
func (r *recordResource) MoveState(context.Context) []resource.StateMover {
	return []resource.StateMover{{StateMover: moveFromSighery}}
}

// moveFromSighery copies a Sighery record's state. Values are kept exactly as
// they were, quotes and trailing dots included, so a configuration copied
// over unchanged plans no change. Leaving the target state unset tells the
// framework this mover doesn't handle the source.
func moveFromSighery(ctx context.Context, req resource.MoveStateRequest, resp *resource.MoveStateResponse) {
	if !fromSighery(req.SourceProviderAddress) {
		return
	}
	suffix, ok := strings.CutPrefix(req.SourceTypeName, "njalla_record_")
	if !ok || !sigheryTypes[njalla.CanonicalType(suffix)] {
		return
	}
	typ := njalla.CanonicalType(suffix)
	if req.SourceSchemaVersion != 0 {
		resp.Diagnostics.AddError("Unsupported Sighery/njalla state",
			fmt.Sprintf("%s is at schema version %d; only version 0 (Sighery/njalla up to v0.10.0) can be moved.", req.SourceTypeName, req.SourceSchemaVersion))
		return
	}
	if req.SourceRawState == nil || len(req.SourceRawState.JSON) == 0 {
		resp.Diagnostics.AddError("Missing Sighery/njalla state", "The moved resource has no state to copy.")
		return
	}

	var old map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(req.SourceRawState.JSON))
	dec.UseNumber()
	if err := dec.Decode(&old); err != nil {
		resp.Diagnostics.AddError("Unreadable Sighery/njalla state", err.Error())
		return
	}
	id, domain := rawString(old["id"]), rawString(old["domain"])
	if id == "" || domain == "" {
		resp.Diagnostics.AddError("Incomplete Sighery/njalla state",
			fmt.Sprintf("%s has no id or no domain in state, so it can't be found at Njalla. Import it instead.", req.SourceTypeName))
		return
	}
	ttl, err := rawInt(old["ttl"])
	if err != nil {
		resp.Diagnostics.AddError("Unreadable Sighery/njalla state", "ttl: "+err.Error())
		return
	}
	priority, err := rawInt(old["priority"])
	if err != nil {
		resp.Diagnostics.AddError("Unreadable Sighery/njalla state", "priority: "+err.Error())
		return
	}

	m := recordModel{
		ID:           types.StringValue(id),
		Domain:       types.StringValue(domain),
		Type:         types.StringValue(typ),
		Name:         types.StringValue(rawString(old["name"])),
		Content:      optString(rawString(old["content"])),
		TTL:          types.Int64PointerValue(ttl),
		Priority:     types.Int64PointerValue(onlyFor(prioTypes, typ, priority)),
		Weight:       types.Int64Null(),
		Port:         types.Int64Null(),
		Target:       types.StringNull(),
		SSHAlgorithm: types.Int64Null(),
		SSHType:      types.Int64Null(),
		UpdateKey:    types.StringNull(),
		UpdateURL:    types.StringNull(),
	}
	if m.Name.ValueString() == "" {
		m.Name = types.StringValue("@") // Sighery's default
	}
	resp.Diagnostics.Append(resp.TargetState.Set(ctx, m)...)
}

// fromSighery reports whether a moved resource's source provider may be
// Sighery/njalla. That is Sighery's own address, but also this provider's:
// OpenTofu (seen in 1.13) looks the source provider up per resource in the
// previous run's state, and once it has read one instance of a resource with
// several (count or for_each), it may already have rewritten that resource to
// this provider. Later instances then arrive as if they came from here. This
// provider has no njalla_record_<type> resources of its own, so with those
// source types this address can only mean Sighery state.
func fromSighery(address string) bool {
	address = strings.ToLower(address)
	return strings.HasSuffix(address, "/sighery/njalla") || strings.HasSuffix(address, "/free-kittens/njalla")
}

// rawString reads a JSON string, or a number as its text. Anything else,
// including null, is "".
func rawString(b json.RawMessage) string {
	var s string
	if json.Unmarshal(b, &s) == nil {
		return s
	}
	var n json.Number
	if json.Unmarshal(b, &n) == nil {
		return n.String()
	}
	return ""
}

// rawInt reads a JSON number or numeric string. Missing, null and "" are nil.
func rawInt(b json.RawMessage) (*int64, error) {
	s := strings.Trim(strings.TrimSpace(string(b)), `"`)
	if s == "" || s == "null" {
		return nil, nil
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("expected an integer, got %s", b)
	}
	return &v, nil
}
