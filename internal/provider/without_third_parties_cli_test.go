package provider

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
	"github.com/free-kittens/terraform-provider-njalla/internal/njalla/njallatest"
)

// TestWithoutThirdParties_CLI runs the example from the "Without third
// parties" guide through OpenTofu, as its reader would: the provider comes
// from a local folder, the state is kept locally and encrypted, and the API
// is reached over Tor. Every connection goes through a SOCKS5 proxy that
// stands in for Tor and knows only the onion name, so the test fails if
// OpenTofu or the provider contacts anything else, a registry included.
func TestWithoutThirdParties_CLI(t *testing.T) {
	cli := os.Getenv("TF_ACC_TERRAFORM_PATH")
	if cli == "" {
		t.Skip("set TF_ACC_TERRAFORM_PATH to run the CLI (make test does)")
	}
	if out, err := exec.Command(cli, "version").Output(); err != nil || !bytes.Contains(out, []byte("OpenTofu")) {
		t.Skip("the example encrypts its state, which only OpenTofu can do")
	}

	example := filepath.Join("..", "..", "examples", "guides", "without-third-parties")
	mainTF, err := os.ReadFile(filepath.Join(example, "main.tf"))
	if err != nil {
		t.Fatal(err)
	}
	cliRC, err := os.ReadFile(filepath.Join(example, "cli.tofurc"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`version = "([0-9.]+)"`).FindSubmatch(mainTF)
	if m == nil {
		t.Fatal("main.tf pins no exact provider version")
	}
	version := string(m[1])

	const onion = "njalla-test.onion"
	fake := njallatest.NewServer(t, "test-token", "example.com")
	proxy := njallatest.NewSOCKS5(t, map[string]string{onion + ":80": strings.TrimPrefix(fake.URL, "http://")})

	// The mirror's unpacked layout, with a provider built the way the guide
	// builds it.
	dir := t.TempDir()
	mirror, work := filepath.Join(dir, "providers"), filepath.Join(dir, "work")
	bin := filepath.Join(mirror, "registry.opentofu.org", "free-kittens", "njalla", version,
		runtime.GOOS+"_"+runtime.GOARCH, exe("terraform-provider-njalla_v"+version))
	build := exec.Command("go", "build", "-trimpath", "-ldflags", "-s -w -X main.version="+version, "-o", bin, ".")
	build.Dir = filepath.Join("..", "..")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building the provider: %v\n%s", err, out)
	}
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}

	// The example as it is, but with the mirror in this test's folder and
	// the onion name the proxy knows.
	rc := regexp.MustCompile(`path\s*=\s*"[^"]*"`).ReplaceAll(cliRC, fmt.Appendf(nil, "path = %q", mirror))
	if bytes.Equal(rc, cliRC) {
		t.Fatal("cli.tofurc has no mirror path")
	}
	cfg := bytes.Replace(mainTF, []byte(njalla.OnionEndpoint), []byte("http://"+onion+"/"), 1)
	if bytes.Equal(cfg, mainTF) {
		t.Fatal("main.tf doesn't use Njalla's onion endpoint")
	}
	if err := os.WriteFile(filepath.Join(dir, "cli.tofurc"), rc, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "main.tf"), cfg, 0o600); err != nil {
		t.Fatal(err)
	}

	const passphrase = "test-passphrase-for-the-example"
	run := func(args ...string) (string, int) {
		t.Helper()
		cmd := exec.Command(cli, args...)
		cmd.Dir = work
		// Drop the proxy and endpoint settings of the machine running the
		// test, then send everything through the proxy.
		for _, kv := range os.Environ() {
			name, _, _ := strings.Cut(kv, "=")
			if !strings.HasSuffix(strings.ToUpper(name), "_PROXY") && name != envEndpoint && name != "TF_PLUGIN_CACHE_DIR" {
				cmd.Env = append(cmd.Env, kv)
			}
		}
		cmd.Env = append(cmd.Env,
			"TF_CLI_CONFIG_FILE="+filepath.Join(dir, "cli.tofurc"),
			"TF_IN_AUTOMATION=1", "TF_INPUT=0",
			"HTTPS_PROXY=socks5h://"+proxy.Addr, "HTTP_PROXY=socks5h://"+proxy.Addr,
			envToken+"="+fake.Token, "TF_VAR_state_passphrase="+passphrase)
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

	if out, code := run("init", "-no-color"); code != 0 {
		t.Fatalf("init failed (%d):\n%s", code, out)
	}
	if asked := proxy.Asked(); len(asked) != 0 {
		t.Fatalf("init made connections, want none: %v", asked)
	}
	if out, code := run("apply", "-no-color", "-auto-approve"); code != 0 {
		t.Fatalf("apply failed (%d):\n%s", code, out)
	}
	if out, code := run("plan", "-no-color", "-detailed-exitcode"); code != 0 {
		t.Fatalf("plan after apply wants changes or failed (%d):\n%s", code, out)
	}
	for _, a := range proxy.Asked() {
		if a != onion+":80" {
			t.Fatalf("a connection went to %q, want only %q: %v", a, onion+":80", proxy.Asked())
		}
	}
	if n := fake.Calls()["add-record"]; n != 1 {
		t.Fatalf("add-record was called %d times, want 1", n)
	}

	state, err := os.ReadFile(filepath.Join(work, "terraform.tfstate"))
	if err != nil {
		t.Fatalf("the state isn't kept locally: %v", err)
	}
	if !bytes.Contains(state, []byte(`"encrypted_data"`)) {
		t.Fatalf("the state isn't encrypted:\n%s", state)
	}
	for _, s := range []string{"192.0.2.10", "example.com", "njalla_record"} {
		if bytes.Contains(state, []byte(s)) {
			t.Fatalf("the encrypted state shows %q", s)
		}
	}
}
