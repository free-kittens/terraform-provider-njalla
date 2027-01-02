package provider

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
	"github.com/free-kittens/terraform-provider-njalla/internal/njalla/njallatest"
)

// TestGuides_CLI runs the examples of the guides through the real CLI, as
// their readers would, against the fake API. It also checks that each guide
// names every API method its example calls: readers limit their token to the
// methods the guide lists, so a missing one would stop them halfway.
func TestGuides_CLI(t *testing.T) {
	cli := os.Getenv("TF_ACC_TERRAFORM_PATH")
	if cli == "" {
		t.Skip("set TF_ACC_TERRAFORM_PATH to run the CLI (make test does)")
	}
	bin := t.TempDir()
	build := exec.Command("go", "build", "-o", filepath.Join(bin, exe("terraform-provider-njalla")), ".")
	build.Dir = filepath.Join("..", "..")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building the provider: %v\n%s", err, out)
	}

	t.Run("getting-started", func(t *testing.T) {
		g := newGuide(t, cli, bin, "getting-started")
		mx := g.fake.Seed(njalla.Record{Domain: "example.com", Type: "MX", Name: "@", Content: "mail.example.com", Prio: ptr(10), TTL: ptr(3600)})

		main := g.example("main.tf")
		g.write("main.tf", main)
		g.apply("1 to add, 0 to change, 0 to destroy")

		changed := strings.Replace(main, "managed with OpenTofu", "changed", 1)
		if changed == main {
			t.Fatal("main.tf doesn't have the content the test changes")
		}
		g.write("main.tf", changed)
		g.apply("0 to add, 1 to change, 0 to destroy")

		g.write("import.tf", g.example("import.tf"))
		g.apply("1 to import, 0 to add, 0 to change, 0 to destroy")
		if recs := g.fake.Records("example.com"); len(recs) != 2 || !slices.ContainsFunc(recs, func(r njalla.Record) bool { return r.ID == mx }) {
			t.Errorf("want the new record and the imported one, got %d records", len(recs))
		}

		if out, code := g.run("destroy", "-no-color", "-auto-approve"); code != 0 {
			t.Fatalf("destroy failed (%d):\n%s", code, out)
		}
		g.methodsInGuide()
	})

	t.Run("complete-setup", func(t *testing.T) {
		g := newGuide(t, cli, bin, "complete-setup")
		key := filepath.Join(t.TempDir(), "id_ed25519.pub")
		if err := os.WriteFile(key, []byte(testKey+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		main := g.example("main.tf")
		cfg := strings.Replace(main, "~/.ssh/id_ed25519.pub", filepath.ToSlash(key), 1)
		if cfg == main {
			t.Fatal("main.tf doesn't read the SSH key the test replaces")
		}
		g.write("main.tf", cfg)
		g.apply("10 to add, 0 to change, 0 to destroy")

		srvs := g.fake.Servers()
		if len(srvs) != 1 || !srvs[0].Autorenew || srvs[0].ReverseName != "example.com" || srvs[0].SSHKey != testKey {
			t.Fatalf("servers at Njalla: %+v", srvs)
		}
		srv, err := g.fake.Client().GetServer(context.Background(), srvs[0].ID)
		if err != nil || srv == nil {
			t.Fatalf("reading the server: %v", err)
		}
		for _, r := range g.fake.Records("example.com") {
			if (r.Type == "A" || r.Type == "AAAA") && !slices.Contains(srv.IPs, r.Content) {
				t.Errorf("the %s record has %s, not one of the server's addresses %v", r.Type, r.Content, srv.IPs)
			}
		}

		out, code := g.run("destroy", "-no-color", "-auto-approve")
		if code == 0 || !strings.Contains(out, "prevent_destroy") {
			t.Fatalf("destroy wasn't refused (%d):\n%s", code, out)
		}
		g.methodsInGuide()
	})

	t.Run("acme-token", func(t *testing.T) {
		g := newGuide(t, cli, bin, "acme-token")
		g.write("main.tf", g.example("main.tf"))
		out := g.apply("1 to add, 0 to change, 0 to destroy")

		token := func() njalla.Token {
			t.Helper()
			list, err := g.fake.Client().ListTokens(context.Background())
			if err != nil || len(list) != 1 {
				t.Fatalf("want one token, got %d (%v)", len(list), err)
			}
			return list[0]
		}
		tok := token()
		slices.Sort(tok.Methods)
		for what, l := range map[string][2][]string{
			"domains":  {tok.Domains, {"example.com"}},
			"from":     {tok.From, {"203.0.113.7"}},
			"methods":  {tok.Methods, {"add-record", "list-records", "remove-record"}},
			"prefixes": {tok.Prefixes, {"_acme-challenge"}},
			"types":    {tok.Types, {"TXT"}},
		} {
			if !slices.Equal(l[0], l[1]) {
				t.Errorf("the token's %s are %v, want %v", what, l[0], l[1])
			}
		}
		if strings.Contains(out, tok.Key) {
			t.Error("the apply shows the key")
		}
		if got, code := g.run("output", "-raw", "acme_token"); code != 0 || got != tok.Key {
			t.Errorf("the output isn't the token's key (exit %d)", code)
		}

		if out, code := g.run("apply", "-no-color", "-auto-approve", "-replace=njalla_api_token.acme"); code != 0 {
			t.Fatalf("replacing the token failed (%d):\n%s", code, out)
		}
		if token().Key == tok.Key {
			t.Error("the token still has its old key")
		}
		g.methodsInGuide()
	})
}

// guide is one guide's example, run in a folder of its own.
type guide struct {
	t               *testing.T
	cli, name, work string
	env             []string
	fake            *njallatest.Server
}

func newGuide(t *testing.T, cli, bin, name string) *guide {
	t.Helper()
	dir := t.TempDir()
	g := &guide{t: t, cli: cli, name: name, work: filepath.Join(dir, "work"), fake: njallatest.NewServer(t, "test-token", "example.com")}
	if err := os.MkdirAll(g.work, 0o700); err != nil {
		t.Fatal(err)
	}
	rc := filepath.Join(dir, "cli.rc")
	if err := os.WriteFile(rc, fmt.Appendf(nil, `provider_installation {
  dev_overrides {
    "registry.opentofu.org/free-kittens/njalla" = %[1]q
    "registry.terraform.io/free-kittens/njalla" = %[1]q
  }
  direct {}
}
`, bin), 0o600); err != nil {
		t.Fatal(err)
	}
	g.env = append(os.Environ(), "TF_CLI_CONFIG_FILE="+rc, "TF_IN_AUTOMATION=1", "TF_INPUT=0", "CHECKPOINT_DISABLE=1",
		envToken+"="+g.fake.Token, envEndpoint+"="+g.fake.URL)
	return g
}

// example returns a file of the guide's example.
func (g *guide) example(file string) string {
	g.t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "examples", "guides", g.name, file))
	if err != nil {
		g.t.Fatal(err)
	}
	return string(b)
}

func (g *guide) write(file, content string) {
	g.t.Helper()
	if err := os.WriteFile(filepath.Join(g.work, file), []byte(content), 0o600); err != nil {
		g.t.Fatal(err)
	}
}

func (g *guide) run(args ...string) (string, int) {
	g.t.Helper()
	cmd := exec.Command(g.cli, args...)
	cmd.Dir, cmd.Env = g.work, g.env
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		g.t.Fatalf("%s %v: %v", g.cli, args, err)
	}
	return out.String(), cmd.ProcessState.ExitCode()
}

// apply plans, checks the plan says want, applies it, and checks that
// nothing is left to change.
func (g *guide) apply(want string) string {
	g.t.Helper()
	out, code := g.run("plan", "-no-color", "-out=tfplan")
	if code != 0 || !strings.Contains(out, want) {
		g.t.Fatalf("the plan (exit %d) doesn't say %q:\n%s", code, want, out)
	}
	applied, code := g.run("apply", "-no-color", "tfplan")
	if code != 0 {
		g.t.Fatalf("apply failed (%d):\n%s", code, applied)
	}
	if out, code := g.run("plan", "-no-color", "-detailed-exitcode"); code != 0 {
		g.t.Fatalf("the plan after the apply isn't empty (exit %d):\n%s", code, out)
	}
	return out + applied
}

// methodsInGuide checks that the guide names every API method that was
// called.
func (g *guide) methodsInGuide() {
	g.t.Helper()
	text, err := os.ReadFile(filepath.Join("..", "..", "templates", "guides", g.name+".md.tmpl"))
	if err != nil {
		g.t.Fatal(err)
	}
	for m := range g.fake.Calls() {
		if !bytes.Contains(text, []byte("`"+m+"`")) {
			g.t.Errorf("the example calls %s, which the guide doesn't say the token needs", m)
		}
	}
}
