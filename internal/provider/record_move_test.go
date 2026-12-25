package provider

import (
	"context"
	"math/big"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// moveResourceState calls the provider the way OpenTofu and Terraform do for
// a moved block, and returns the new state's attributes as strings ("" for
// null) and any error diagnostics.
func moveResourceState(t *testing.T, sourceProvider, sourceType string, version int64, rawJSON string) (map[string]string, []string) {
	t.Helper()
	ctx := context.Background()
	server, err := protoV6ProviderFactories["njalla"]()
	if err != nil {
		t.Fatal(err)
	}
	schemas, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := server.MoveResourceState(ctx, &tfprotov6.MoveResourceStateRequest{
		SourceProviderAddress: sourceProvider,
		SourceTypeName:        sourceType,
		SourceSchemaVersion:   version,
		SourceState:           &tfprotov6.RawState{JSON: []byte(rawJSON)},
		TargetTypeName:        "njalla_record",
	})
	if err != nil {
		t.Fatal(err)
	}
	var errs []string
	for _, d := range resp.Diagnostics {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			errs = append(errs, d.Summary+": "+d.Detail)
		}
	}
	if len(errs) > 0 || resp.TargetState == nil {
		return nil, errs
	}

	val, err := resp.TargetState.Unmarshal(schemas.ResourceSchemas["njalla_record"].ValueType())
	if err != nil {
		t.Fatal(err)
	}
	var attrs map[string]tftypes.Value
	if err := val.As(&attrs); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for k, v := range attrs {
		if v.IsNull() {
			out[k] = ""
			continue
		}
		if v.Type().Is(tftypes.Number) {
			var n big.Float
			_ = v.As(&n)
			out[k] = n.Text('f', -1)
			continue
		}
		var s string
		_ = v.As(&s)
		out[k] = s
	}
	return out, nil
}

func TestMoveFromSighery(t *testing.T) {
	const sighery = "registry.terraform.io/sighery/njalla"
	tests := []struct {
		name, provider, typ, raw string
		want                     map[string]string
	}{
		{
			name: "MX keeps its trailing dot and priority",
			typ:  "njalla_record_mx",
			raw:  `{"id":"2975001","domain":"example.com","name":"@","ttl":900,"priority":10,"content":"mail.example.com."}`,
			want: map[string]string{"id": "2975001", "domain": "example.com", "type": "MX", "name": "@", "ttl": "900", "priority": "10", "content": "mail.example.com.", "weight": "", "update_key": ""},
		},
		{
			name: "quoted TXT stays quoted",
			typ:  "njalla_record_txt",
			raw:  `{"id":"2975002","domain":"example.com","name":"@","ttl":900,"content":"\"v=spf1 -all\""}`,
			want: map[string]string{"type": "TXT", "content": `"v=spf1 -all"`, "priority": ""},
		},
		{
			name:     "OpenTofu registry address, numbers as strings, empty name",
			provider: "registry.opentofu.org/sighery/njalla",
			typ:      "njalla_record_aaaa",
			raw:      `{"id":2975003,"domain":"example.com","name":"","ttl":"10800","content":"2001:db8::1"}`,
			want:     map[string]string{"id": "2975003", "type": "AAAA", "name": "@", "ttl": "10800"},
		},
		{
			// OpenTofu can pass later instances of a resource with several
			// under this provider's address, once the first has moved.
			name:     "a later for_each instance, passed under this provider's address",
			provider: "registry.opentofu.org/free-kittens/njalla",
			typ:      "njalla_record_mx",
			raw:      `{"id":"2964070","domain":"example.com","name":"@","ttl":900,"priority":20,"content":"aspmx2.migadu.com"}`,
			want:     map[string]string{"id": "2964070", "type": "MX", "priority": "20", "content": "aspmx2.migadu.com"},
		},
		{
			name: "CAA",
			typ:  "njalla_record_caa",
			raw:  `{"id":"2975004","domain":"example.com","name":"@","ttl":900,"content":"0 issue \"letsencrypt.org\""}`,
			want: map[string]string{"type": "CAA", "content": `0 issue "letsencrypt.org"`},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := tc.provider
			if p == "" {
				p = sighery
			}
			got, errs := moveResourceState(t, p, tc.typ, 0, tc.raw)
			if len(errs) > 0 {
				t.Fatalf("errors: %v", errs)
			}
			for k, want := range tc.want {
				if got[k] != want {
					t.Errorf("%s = %q, want %q", k, got[k], want)
				}
			}
		})
	}
}

func TestMoveFromSighery_Refused(t *testing.T) {
	raw := `{"id":"1","domain":"example.com","name":"@","ttl":900,"content":"192.0.2.1"}`
	tests := []struct {
		name, provider, typ string
		version             int64
		raw, wantErr        string
	}{
		{"another provider's resource", "registry.terraform.io/someone/njalla", "njalla_record_a", 0, raw, "Unable to Move Resource State"},
		{"a Sighery type that isn't a record", "registry.terraform.io/sighery/njalla", "njalla_domain", 0, raw, "Unable to Move Resource State"},
		{"this provider's own resource type", "registry.opentofu.org/free-kittens/njalla", "njalla_dnssec_record", 0, raw, "Unable to Move Resource State"},
		{"a newer schema version", "registry.terraform.io/sighery/njalla", "njalla_record_a", 1, raw, "schema version 1"},
		{"no id in state", "registry.terraform.io/sighery/njalla", "njalla_record_a", 0, `{"domain":"example.com","ttl":900,"content":"192.0.2.1"}`, "Import it instead"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, errs := moveResourceState(t, tc.provider, tc.typ, tc.version, tc.raw)
			if !strings.Contains(strings.Join(errs, "\n"), tc.wantErr) {
				t.Fatalf("errors %v, want one containing %q", errs, tc.wantErr)
			}
		})
	}
}
