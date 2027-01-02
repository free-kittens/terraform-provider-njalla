package provider

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
	"github.com/free-kittens/terraform-provider-njalla/internal/njalla/njallatest"
)

// TestMoveFromSighery_CLI runs the migration in docs/guides through the real
// CLI: a state written by Sighery/njalla, a configuration rewritten to
// njalla_record with moved blocks, then plan and apply. The records must keep
// their ids, the plan must change nothing, and nothing may be written to
// Njalla. The CLI loads the old provider's schema for the old state, so
// internal/sigherystub stands in for Sighery/njalla; it refuses any change,
// so the test also shows the old provider is never asked to do anything.
//
// The testing library can't start from an existing state, so this drives the
// CLI itself, always against the fake API.
func TestMoveFromSighery_CLI(t *testing.T) {
	cli := os.Getenv("TF_ACC_TERRAFORM_PATH")
	if cli == "" {
		t.Skip("set TF_ACC_TERRAFORM_PATH to run the CLI (make test does)")
	}
	t.Run("moved blocks", func(t *testing.T) { testSigheryMigration(t, cli, "moved") })
	t.Run("removed and import blocks", func(t *testing.T) { testSigheryMigration(t, cli, "import") })
}

func testSigheryMigration(t *testing.T, cli, mode string) {
	const domain = "example.test"
	fake := njallatest.NewServer(t, "test-token", domain)

	// Records as Sighery users have them: a quoted SPF, MX records with a
	// trailing dot, an A and an AAAA under the same resource name, and
	// resources with several instances. With several instances OpenTofu
	// sometimes hands later instances over as if they came from this
	// provider already, so the move must accept that too.
	type old struct {
		typ, name string // Sighery resource type suffix and name
		key       any    // instance key: nil, a count index or a for_each key
		newAddr   string // the instance's address after the move
		rec       njalla.Record
	}
	olds := []old{
		{"a", "apex", nil, "njalla_record.a_apex", njalla.Record{Type: "A", Name: "@", Content: "192.0.2.70", TTL: ptr(10800)}},
		{"aaaa", "apex", 0, "njalla_record.aaaa_apex[0]", njalla.Record{Type: "AAAA", Name: "@", Content: "2001:db8::70", TTL: ptr(10800)}},
		{"mx", "apex", "primary", `njalla_record.mx["primary"]`, njalla.Record{Type: "MX", Name: "@", Content: "mail." + domain + ".", Prio: ptr(10), TTL: ptr(900)}},
		{"mx", "apex", "secondary", `njalla_record.mx["secondary"]`, njalla.Record{Type: "MX", Name: "@", Content: "mail2." + domain + ".", Prio: ptr(20), TTL: ptr(900)}},
		{"txt", "spf", nil, "njalla_record.spf", njalla.Record{Type: "TXT", Name: "@", Content: `"v=spf1 -all"`, TTL: ptr(900)}},
	}
	for _, k := range []string{"key1", "key2", "key3"} {
		olds = append(olds, old{"cname", "dkim", k, fmt.Sprintf("njalla_record.dkim[%q]", k),
			njalla.Record{Type: "CNAME", Name: k + "._domainkey", Content: k + "." + domain + "._domainkey.example.test", TTL: ptr(900)}})
	}

	type instance struct {
		SchemaVersion int            `json:"schema_version"`
		IndexKey      any            `json:"index_key,omitempty"`
		Attributes    map[string]any `json:"attributes"`
	}
	type stateResource struct {
		Mode      string     `json:"mode"`
		Type      string     `json:"type"`
		Name      string     `json:"name"`
		Each      string     `json:"each,omitempty"`
		Provider  string     `json:"provider"`
		Instances []instance `json:"instances"`
	}
	var resources []*stateResource
	byAddr := map[string]*stateResource{}
	ids := map[string]string{} // new instance address -> id
	for _, o := range olds {
		o.rec.Domain = domain
		id := fake.Seed(o.rec)
		ids[o.newAddr] = id
		attrs := map[string]any{"id": id, "domain": domain, "name": o.rec.Name, "ttl": *o.rec.TTL, "content": o.rec.Content}
		if o.rec.Prio != nil {
			attrs["priority"] = *o.rec.Prio
		}
		addr := "njalla_record_" + o.typ + "." + o.name
		r := byAddr[addr]
		if r == nil {
			r = &stateResource{Mode: "managed", Type: "njalla_record_" + o.typ, Name: o.name,
				Provider: `provider["registry.terraform.io/sighery/njalla"]`}
			switch o.key.(type) {
			case int:
				r.Each = "list"
			case string:
				r.Each = "map"
			}
			byAddr[addr] = r
			resources = append(resources, r)
		}
		r.Instances = append(r.Instances, instance{Attributes: attrs, IndexKey: o.key})
	}
	state, err := json.MarshalIndent(map[string]any{
		"version": 4, "terraform_version": "1.11.0", "serial": 1,
		"lineage": "00000000-0000-0000-0000-000000000001", "outputs": map[string]any{},
		"resources": resources,
	}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	bin, oldBin, work := filepath.Join(dir, "bin"), filepath.Join(dir, "sighery"), filepath.Join(dir, "work")
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	for out, pkg := range map[string]string{bin: ".", oldBin: "./internal/sigherystub"} {
		build := exec.Command("go", "build", "-o", filepath.Join(out, exe("terraform-provider-njalla")), pkg)
		build.Dir = filepath.Join("..", "..")
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("building %s: %v\n%s", pkg, err, out)
		}
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "cli.rc"), fmt.Sprintf(`provider_installation {
  dev_overrides {
    "registry.opentofu.org/free-kittens/njalla" = %[1]q
    "registry.terraform.io/free-kittens/njalla" = %[1]q
    "registry.opentofu.org/sighery/njalla"      = %[2]q
    "registry.terraform.io/sighery/njalla"      = %[2]q
  }
  direct {}
}
`, bin, oldBin))
	write(filepath.Join(work, "terraform.tfstate"), string(state))
	write(filepath.Join(work, "main.tf"), migratedConfig(domain, mode, ids))

	run := func(args ...string) (string, int) {
		t.Helper()
		cmd := exec.Command(cli, args...)
		cmd.Dir = work
		cmd.Env = append(os.Environ(),
			"TF_CLI_CONFIG_FILE="+filepath.Join(dir, "cli.rc"),
			"TF_IN_AUTOMATION=1", "TF_INPUT=0", "CHECKPOINT_DISABLE=1",
			envToken+"="+fake.Token, envEndpoint+"="+fake.URL)
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		err := cmd.Run()
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return out.String(), exit.ExitCode()
		}
		if err != nil {
			t.Fatalf("%s %v: %v", cli, args, err)
		}
		return out.String(), 0
	}
	writes := func() int {
		c := fake.Calls()
		return c["add-record"] + c["edit-record"] + c["remove-record"]
	}

	out, code := run("plan", "-no-color", "-out=move.tfplan")
	if code != 0 {
		t.Fatalf("plan failed (%d):\n%s", code, out)
	}
	t.Logf("plan:\n%s", out)
	switch mode {
	case "moved":
		if n := strings.Count(out, "has moved to njalla_record."); n != len(olds) {
			t.Errorf("plan shows %d moves, want %d:\n%s", n, len(olds), out)
		}
		if !strings.Contains(out, "0 to add, 0 to change, 0 to destroy") {
			t.Errorf("plan changes something:\n%s", out)
		}
	case "import":
		if want := fmt.Sprintf("%d to import, 0 to add, 0 to change, 0 to destroy", len(olds)); !strings.Contains(out, want) {
			t.Errorf("plan doesn't say %q:\n%s", want, out)
		}
	}

	if out, code = run("apply", "-no-color", "move.tfplan"); code != 0 {
		t.Fatalf("apply failed (%d):\n%s", code, out)
	}
	if out, code = run("plan", "-no-color", "-detailed-exitcode"); code != 0 {
		t.Fatalf("plan after the migration isn't empty (exit %d):\n%s", code, out)
	}

	out, code = run("show", "-json")
	if code != 0 {
		t.Fatalf("show failed:\n%s", out)
	}
	var shown struct {
		Values struct {
			RootModule struct {
				Resources []struct {
					Address      string         `json:"address"`
					Type         string         `json:"type"`
					ProviderName string         `json:"provider_name"`
					Values       map[string]any `json:"values"`
				} `json:"resources"`
			} `json:"root_module"`
		} `json:"values"`
	}
	if err := json.Unmarshal([]byte(out), &shown); err != nil {
		t.Fatalf("reading show -json: %v", err)
	}
	got := shown.Values.RootModule.Resources
	if len(got) != len(olds) {
		t.Fatalf("state has %d resources, want %d", len(got), len(olds))
	}
	for _, r := range got {
		if r.Type != "njalla_record" || !strings.HasSuffix(r.ProviderName, "/free-kittens/njalla") {
			t.Errorf("%s: type %s from %s, want njalla_record from free-kittens/njalla", r.Address, r.Type, r.ProviderName)
		}
		if id, _ := r.Values["id"].(string); id != ids[r.Address] {
			t.Errorf("%s: id %q, want the original record's %q", r.Address, id, ids[r.Address])
		}
	}
	if n := writes(); n != 0 {
		t.Errorf("the move sent %d writes to Njalla, want none: %v", n, fake.Calls())
	}
	if recs := fake.Records(domain); len(recs) != len(olds) {
		t.Errorf("domain has %d records, want %d", len(recs), len(olds))
	}
}

// migratedConfig is the configuration after the migration, written the way
// docs/guides/moving-from-sighery.md describes. With moved blocks, values stay
// exactly as Sighery stored them. With removed and import blocks, they are
// written the way an import stores them: no quotes, no trailing dots. ids maps
// each new instance address to its record's id.
func migratedConfig(domain, mode string, ids map[string]string) string {
	mx1, mx2, spf := "mail."+domain+".", "mail2."+domain+".", `\"v=spf1 -all\"`
	if mode == "import" {
		mx1, mx2, spf = "mail."+domain, "mail2."+domain, "v=spf1 -all"
	}
	type res struct {
		oldAddr, newAddr string
		instances        []string // new instance addresses, for import blocks
		body             string
	}
	resources := []res{
		{"njalla_record_a.apex", "njalla_record.a_apex", []string{"njalla_record.a_apex"}, `
  domain  = %[1]q
  name    = "@"
  type    = "A"
  ttl     = 10800
  content = "192.0.2.70"`},
		{"njalla_record_aaaa.apex", "njalla_record.aaaa_apex", []string{"njalla_record.aaaa_apex[0]"}, `
  count   = 1
  domain  = %[1]q
  name    = "@"
  type    = "AAAA"
  ttl     = 10800
  content = "2001:db8::70"`},
		{"njalla_record_mx.apex", "njalla_record.mx", []string{`njalla_record.mx["primary"]`, `njalla_record.mx["secondary"]`}, `
  for_each = {
    primary   = { host = "` + mx1 + `", priority = 10 }
    secondary = { host = "` + mx2 + `", priority = 20 }
  }

  domain   = %[1]q
  name     = "@"
  type     = "MX"
  ttl      = 900
  priority = each.value.priority
  content  = each.value.host`},
		{"njalla_record_txt.spf", "njalla_record.spf", []string{"njalla_record.spf"}, `
  domain  = %[1]q
  name    = "@"
  type    = "TXT"
  ttl     = 900
  content = "` + spf + `"`},
		{"njalla_record_cname.dkim", "njalla_record.dkim", []string{`njalla_record.dkim["key1"]`, `njalla_record.dkim["key2"]`, `njalla_record.dkim["key3"]`}, `
  for_each = toset(["key1", "key2", "key3"])

  domain  = %[1]q
  name    = "${each.key}._domainkey"
  type    = "CNAME"
  ttl     = 900
  content = "${each.key}.%[1]s._domainkey.example.test"`},
	}
	var b strings.Builder
	b.WriteString(`
terraform {
  required_providers {
    njalla = {
      source = "free-kittens/njalla"
    }
  }
}

provider "njalla" {}
`)
	for _, r := range resources {
		name := strings.TrimPrefix(r.newAddr, "njalla_record.")
		fmt.Fprintf(&b, "\nresource \"njalla_record\" %q {%s\n}\n", name, fmt.Sprintf(r.body, domain))
		if mode == "moved" {
			fmt.Fprintf(&b, "\nmoved {\n  from = %s\n  to   = %s\n}\n", r.oldAddr, r.newAddr)
			continue
		}
		fmt.Fprintf(&b, "\nremoved {\n  from = %s\n\n  lifecycle {\n    destroy = false\n  }\n}\n", r.oldAddr)
		for _, inst := range r.instances {
			fmt.Fprintf(&b, "\nimport {\n  to = %s\n  id = %q\n}\n", inst, domain+"/"+ids[inst])
		}
	}
	return b.String()
}
