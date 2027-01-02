package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
	"github.com/free-kittens/terraform-provider-njalla/internal/njalla/njallatest"
)

// TestStateUpgrade_CLI starts from a state as v0.5.0 wrote it, with the
// attribute names it had, and a configuration with today's names. The plan
// must be empty, with and without a refresh: without one, a value the
// upgrade lost isn't read back from Njalla.
//
// The testing library can't start from an existing state, so this drives the
// CLI itself, always against the fake API.
func TestStateUpgrade_CLI(t *testing.T) {
	cli := os.Getenv("TF_ACC_TERRAFORM_PATH")
	if cli == "" {
		t.Skip("set TF_ACC_TERRAFORM_PATH to run the CLI (make test does)")
	}
	const domain = "example.test"
	ctx := context.Background()
	fake := njallatest.NewServer(t, "test-token", domain)
	client := fake.Client()

	if err := client.AddGlue(ctx, domain, njalla.Glue{Name: "ns1", Address4: "192.0.2.53", Address6: "2001:db8::53"}); err != nil {
		t.Fatal(err)
	}
	ns := []string{"ns2.example.net", "ns1.example.net"}
	dom, err := client.EditDomain(ctx, domain, njalla.DomainChanges{Nameservers: &ns})
	if err != nil {
		t.Fatal(err)
	}
	name := "tfacc-upgrade"
	tok, err := client.AddToken(ctx, njalla.TokenLimits{Comment: &name, From: []string{"192.0.2.1"}, Methods: []string{"get-tlds"}})
	if err != nil {
		t.Fatal(err)
	}

	// The CLI also keeps which attributes are sensitive. Without that, it
	// plans an update just to mark them.
	managed := func(typ string, attrs map[string]any, sensitive ...string) map[string]any {
		paths := []any{}
		for _, s := range sensitive {
			paths = append(paths, []any{map[string]any{"type": "get_attr", "value": s}})
		}
		return map[string]any{
			"mode": "managed", "type": typ, "name": "test",
			"provider":  `provider["registry.terraform.io/free-kittens/njalla"]`,
			"instances": []any{map[string]any{"schema_version": 0, "attributes": attrs, "sensitive_attributes": paths}},
		}
	}
	state, err := json.Marshal(map[string]any{
		"version": 4, "terraform_version": "1.11.0", "serial": 1,
		"lineage": "00000000-0000-0000-0000-000000000002", "outputs": map[string]any{},
		"resources": []any{
			managed("njalla_glue_record", map[string]any{"id": domain + "/ns1", "domain": domain, "name": "ns1",
				"address4": "192.0.2.53", "address6": "2001:db8::53"}),
			managed("njalla_domain_settings", map[string]any{"id": domain, "domain": domain, "nameservers": ns,
				"dnssec": *dom.DNSSECEnabled, "locked": *dom.Locked, "mail_forwarding": *dom.MailForwarding}),
			managed("njalla_api_token", map[string]any{"id": tokenState(tok).ID.ValueString(), "comment": name,
				"from": tok.From, "allowed_methods": tok.Methods, "allowed_domains": nil, "allowed_servers": nil,
				"allowed_prefixes": nil, "allowed_types": nil, "key": tok.Key, "created": tok.Created}, "key"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	bin, work := filepath.Join(dir, "bin"), filepath.Join(dir, "work")
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-o", filepath.Join(bin, exe("terraform-provider-njalla")), ".")
	build.Dir = filepath.Join("..", "..")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building the provider: %v\n%s", err, out)
	}
	for file, content := range map[string]string{
		filepath.Join(dir, "cli.rc"): fmt.Sprintf(`provider_installation {
  dev_overrides {
    "registry.opentofu.org/free-kittens/njalla" = %[1]q
    "registry.terraform.io/free-kittens/njalla" = %[1]q
  }
  direct {}
}
`, bin),
		filepath.Join(work, "terraform.tfstate"): string(state),
		filepath.Join(work, "main.tf"): fmt.Sprintf(`terraform {
  required_providers {
    njalla = { source = "registry.terraform.io/free-kittens/njalla" }
  }
}

resource "njalla_glue_record" "test" {
  domain       = %[1]q
  name         = "ns1"
  ipv4_address = "192.0.2.53"
  ipv6_address = "2001:db8::53"
}

resource "njalla_domain_settings" "test" {
  domain      = %[1]q
  nameservers = ["ns1.example.net", "ns2.example.net"]
}

resource "njalla_api_token" "test" {
  name            = %[2]q
  allowed_ips     = ["192.0.2.1"]
  allowed_methods = ["get-tlds"]
}
`, domain, name),
	} {
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for _, refresh := range []string{"false", "true"} {
		cmd := exec.Command(cli, "plan", "-no-color", "-detailed-exitcode", "-refresh="+refresh)
		cmd.Dir = work
		cmd.Env = append(os.Environ(),
			"TF_CLI_CONFIG_FILE="+filepath.Join(dir, "cli.rc"),
			"TF_IN_AUTOMATION=1", "TF_INPUT=0", "CHECKPOINT_DISABLE=1",
			envToken+"="+fake.Token, envEndpoint+"="+fake.URL)
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		// Exit code 2 is a plan with changes.
		if err := cmd.Run(); err != nil {
			t.Errorf("plan with -refresh=%s isn't empty (%v):\n%s", refresh, err, strings.ReplaceAll(out.String(), tok.Key, "(key)"))
		}
	}
}
