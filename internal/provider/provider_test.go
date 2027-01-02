package provider

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
	"github.com/free-kittens/terraform-provider-njalla/internal/njalla/njallatest"
)

var protoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"njalla": providerserver.NewProtocol6WithError(New("test")()),
}

// exe is the file name of a program a test builds: the CLI only finds a
// provider on Windows if it ends in .exe.
func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// testEnv is where a test's records live. By default that is an in-memory
// fake of the Njalla API, so `go test` needs no account. With TF_ACC=1,
// NJALLA_API_TOKEN and NJALLA_TEST_DOMAIN set, the same tests run against the
// real API on a domain kept for testing.
//
// Either way the tests drive a real CLI: set TF_ACC_TERRAFORM_PATH to a
// `tofu` or `terraform` binary (see the Makefile).
type testEnv struct {
	Domain string
	Live   bool
	client *njalla.Client
	fake   *njallatest.Server
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	token, domain := os.Getenv(envToken), os.Getenv("NJALLA_TEST_DOMAIN")
	if os.Getenv("TF_ACC") != "" && token != "" && domain != "" {
		return &testEnv{Domain: domain, Live: true, client: liveClient(token)}
	}
	fake := njallatest.NewServer(t, "test-token", "example.test")
	// Point the provider at the fake, even if a real token is set in the shell.
	t.Setenv(envToken, fake.Token)
	t.Setenv(envEndpoint, fake.URL)
	return &testEnv{Domain: "example.test", client: fake.Client(), fake: fake}
}

// liveClient is the tests' own client for the real API. Like the provider,
// it uses NJALLA_API_ENDPOINT if set, so a run over the onion endpoint
// checks its results there too.
func liveClient(token string) *njalla.Client {
	if e := os.Getenv(envEndpoint); e != "" {
		return njalla.New(token, njalla.WithEndpoint(e))
	}
	return njalla.New(token)
}

// run runs the test case: always against the fake, only with TF_ACC against
// the real API. It checks afterwards that every record was deleted.
func (e *testEnv) run(t *testing.T, tc resource.TestCase) {
	t.Helper()
	tc.ProtoV6ProviderFactories = protoV6ProviderFactories
	if tc.CheckDestroy == nil {
		tc.CheckDestroy = e.checkDestroyed
	}
	if e.Live {
		resource.Test(t, tc)
		return
	}
	resource.UnitTest(t, tc)
}

// seed creates a record behind the provider's back, the way the Njalla panel
// may have stored it, and removes it when the test ends if it still exists.
func (e *testEnv) seed(t *testing.T, r njalla.Record) string {
	t.Helper()
	r.Domain = e.Domain
	var id string
	if e.fake != nil {
		id = e.fake.Seed(r)
	} else {
		rec, err := e.client.AddRecord(context.Background(), r)
		if err != nil {
			t.Fatalf("seeding record: %v", err)
		}
		id = rec.ID
	}
	t.Cleanup(func() {
		ctx := context.Background()
		if rec, err := e.client.GetRecord(ctx, e.Domain, id); err == nil && rec != nil {
			_ = e.client.RemoveRecord(ctx, e.Domain, id)
		}
	})
	return id
}

func (e *testEnv) checkDestroyed(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "njalla_record" {
			continue
		}
		rec, err := e.client.GetRecord(context.Background(), rs.Primary.Attributes["domain"], rs.Primary.ID)
		if err != nil {
			return err
		}
		if rec != nil {
			return fmt.Errorf("record %s still exists", rs.Primary.ID)
		}
	}
	return nil
}
