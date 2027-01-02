package provider

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla/njallatest"
)

// TestOnionEndpoint_CLI runs the built provider through the real CLI with an
// onion endpoint, as a user reaching Njalla over Tor would. The provider runs
// in its own process, so it reads the proxy variables from its environment
// as it would for them. A SOCKS5 proxy stands in for Tor and sends the onion
// name to the fake API.
//
// With HTTP_PROXY set, every connection must go to the proxy by name. Without
// it, the provider must stop before any connection or DNS lookup.
func TestOnionEndpoint_CLI(t *testing.T) {
	cli := os.Getenv("TF_ACC_TERRAFORM_PATH")
	if cli == "" {
		t.Skip("set TF_ACC_TERRAFORM_PATH to run the CLI (make test does)")
	}
	const domain, onion = "example.test", "njalla-test.onion"
	fake := njallatest.NewServer(t, "test-token", domain)
	proxy := njallatest.NewSOCKS5(t, map[string]string{onion + ":80": strings.TrimPrefix(fake.URL, "http://")})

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
	if err := os.WriteFile(filepath.Join(dir, "cli.rc"), fmt.Appendf(nil, `provider_installation {
  dev_overrides {
    "registry.opentofu.org/free-kittens/njalla" = %[1]q
    "registry.terraform.io/free-kittens/njalla" = %[1]q
  }
  direct {}
}
`, bin), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "main.tf"), []byte(`terraform {
  required_providers {
    njalla = { source = "free-kittens/njalla" }
  }
}

resource "njalla_record" "www" {
  domain  = "`+domain+`"
  name    = "www"
  type    = "A"
  content = "192.0.2.90"
}
`), 0o600); err != nil {
		t.Fatal(err)
	}

	run := func(proxyEnv []string, args ...string) (string, int) {
		t.Helper()
		cmd := exec.Command(cli, args...)
		cmd.Dir = work
		// Drop the proxy settings of the machine running the test.
		for _, kv := range os.Environ() {
			if name, _, _ := strings.Cut(kv, "="); !strings.HasSuffix(strings.ToUpper(name), "_PROXY") {
				cmd.Env = append(cmd.Env, kv)
			}
		}
		cmd.Env = append(cmd.Env,
			"TF_CLI_CONFIG_FILE="+filepath.Join(dir, "cli.rc"),
			"TF_IN_AUTOMATION=1", "TF_INPUT=0", "CHECKPOINT_DISABLE=1",
			envToken+"="+fake.Token, envEndpoint+"=http://"+onion+"/")
		cmd.Env = append(cmd.Env, proxyEnv...)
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

	t.Run("through the proxy", func(t *testing.T) {
		out, code := run([]string{"HTTP_PROXY=socks5h://" + proxy.Addr}, "apply", "-no-color", "-auto-approve")
		if code != 0 {
			t.Fatalf("apply failed (%d):\n%s", code, out)
		}
		asked := proxy.Asked()
		if len(asked) == 0 {
			t.Fatal("the proxy was not used")
		}
		for _, a := range asked {
			if a != onion+":80" {
				t.Fatalf("the proxy was asked for %q, want only %q: %v", a, onion+":80", asked)
			}
		}
		if n := fake.Calls()["add-record"]; n != 1 {
			t.Fatalf("add-record was called %d times, want 1", n)
		}
	})

	t.Run("without a proxy", func(t *testing.T) {
		asked, calls := len(proxy.Asked()), fake.Calls()
		out, code := run(nil, "plan", "-no-color")
		if code == 0 {
			t.Fatalf("plan succeeded without a proxy:\n%s", out)
		}
		if !strings.Contains(out, "Onion endpoint without a proxy") || !strings.Contains(out, "HTTP_PROXY=socks5h://127.0.0.1:9050") {
			t.Fatalf("plan failed without the expected error:\n%s", out)
		}
		if strings.Contains(out, "no such host") || strings.Contains(out, "lookup") {
			t.Fatalf("the provider tried to look up the onion name:\n%s", out)
		}
		if len(proxy.Asked()) != asked {
			t.Fatal("the proxy was used without being configured")
		}
		if got := fake.Calls(); fmt.Sprint(got) != fmt.Sprint(calls) {
			t.Fatalf("the API was called: %v, before %v", got, calls)
		}
	})
}
