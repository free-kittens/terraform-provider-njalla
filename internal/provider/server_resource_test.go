package provider

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

// envTestServers opts the server tests in against the real API. They order
// real servers, which Njalla bills for, so `make testacc` skips them unless
// it is set to 1.
const envTestServers = "NJALLA_TEST_SERVERS"

const (
	testKey  = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGZha2Uta2V5LWZvci10ZXN0cy1vbmx5LW5vdC1yZWFs tfacc"
	testKey2 = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIHNlY29uZC1mYWtlLWtleS1mb3ItdGVzdHMtb25seSEh tfacc"
)

// newServerEnv is newTestEnv for tests that create servers. On the fake,
// the provider polls every few milliseconds.
func newServerEnv(t *testing.T) *testEnv {
	t.Helper()
	env := newTestEnv(t)
	if env.Live {
		if os.Getenv(envTestServers) != "1" {
			t.Skipf("creates a real server, which Njalla bills for: set %s=1 to run it", envTestServers)
		}
		return env
	}
	setServerTiming(t, 20*time.Second, 5*time.Millisecond)
	return env
}

func setServerTiming(t *testing.T, wait, poll time.Duration) {
	oldWait, oldPoll := serverWait, serverPoll
	serverWait, serverPoll = wait, poll
	t.Cleanup(func() { serverWait, serverPoll = oldWait, oldPoll })
}

func serverConfig(name, os, body string) string {
	return fmt.Sprintf(`
resource "njalla_server" "test" {
  name = %q
  type = "njalla1"
  os   = %q
  %s
}
`, name, os, body)
}

// serversGone checks that every server in the state is gone at Njalla.
func (e *testEnv) serversGone(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "njalla_server" {
			continue
		}
		srv, err := e.client.GetServer(context.Background(), rs.Primary.ID)
		if err != nil {
			return err
		}
		if srv != nil {
			return fmt.Errorf("server %s still exists", rs.Primary.ID)
		}
	}
	// Njalla keeps a removed server in the account until it expires: it
	// must not be left to renew itself. A token that can't list servers
	// can't check that, so the live tests skip it then.
	list, err := e.client.ListServers(context.Background())
	if err != nil {
		if e.Live {
			return nil
		}
		return err
	}
	ours := map[string]bool{}
	for _, rs := range s.RootModule().Resources {
		if rs.Type == "njalla_server" {
			ours[rs.Primary.ID] = true
		}
	}
	for _, srv := range list {
		if ours[srv.ID] && srv.Removed() && srv.Autorenew {
			return fmt.Errorf("server %s was removed with autorenew on", srv.ID)
		}
	}
	return nil
}

// serverAt checks the server at Njalla, not just the state.
func (e *testEnv) serverAt(check func(*njalla.Server) error) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources["njalla_server.test"]
		if !ok {
			return fmt.Errorf("njalla_server.test is not in the state")
		}
		srv, err := e.client.GetServer(context.Background(), rs.Primary.ID)
		if err != nil {
			return err
		}
		if srv == nil {
			return fmt.Errorf("server %s doesn't exist", rs.Primary.ID)
		}
		return check(srv)
	}
}

// stateMatches checks that the state holds what Njalla reports after an
// apply: a type change moves the expiry, and a reinstall is building until
// it's done. The provider has to read both, not keep the old values.
func (e *testEnv) stateMatches(s *terraform.State) error {
	attrs := s.RootModule().Resources["njalla_server.test"].Primary.Attributes
	return e.serverAt(func(srv *njalla.Server) error {
		for k, want := range map[string]string{"expiry": srv.Expiry, "status": srv.Status, "os_state": srv.OSState} {
			if attrs[k] != want {
				return fmt.Errorf("%s in the state is %q, Njalla says %q", k, attrs[k], want)
			}
		}
		if srv.Building() {
			return fmt.Errorf("the apply ended while Njalla was still building the server")
		}
		return nil
	})(s)
}

func TestServer_Lifecycle(t *testing.T) {
	env := newServerEnv(t)
	name := acctest.RandomWithPrefix("tfacc")
	var id string
	sameID := func(s *terraform.State) error {
		got := s.RootModule().Resources["njalla_server.test"].Primary.ID
		if id == "" {
			id = got
		} else if got != id {
			return fmt.Errorf("server id changed from %s to %s: it was replaced", id, got)
		}
		return nil
	}

	env.run(t, resource.TestCase{
		CheckDestroy: env.serversGone,
		Steps: []resource.TestStep{
			{
				Config: serverConfig(name, "debian13", fmt.Sprintf(`
  ssh_key   = %q
  autorenew = false`, testKey)),
				Check: resource.ComposeAggregateTestCheckFunc(
					sameID,
					resource.TestCheckResourceAttrSet("njalla_server.test", "id"),
					resource.TestCheckResourceAttr("njalla_server.test", "name", name),
					resource.TestCheckResourceAttr("njalla_server.test", "os", "debian13"),
					resource.TestMatchResourceAttr("njalla_server.test", "ipv4_address", regexp.MustCompile(`^\d+\.\d+\.\d+\.\d+$`)),
					resource.TestMatchResourceAttr("njalla_server.test", "ipv6_address", regexp.MustCompile(`:`)),
					resource.TestMatchResourceAttr("njalla_server.test", "ips.#", regexp.MustCompile(`^[1-9]`)),
					resource.TestCheckResourceAttrSet("njalla_server.test", "expiry"),
					resource.TestCheckResourceAttr("njalla_server.test", "autorenew", "false"),
					resource.TestCheckNoResourceAttr("njalla_server.test", "months"),
					env.serverAt(func(s *njalla.Server) error {
						if s.Name != name || s.Type != "njalla1" || s.Autorenew {
							return fmt.Errorf("at Njalla: %+v", *s)
						}
						return nil
					}),
				),
			},
			{
				// Whitespace around the key, as file() adds, is no change.
				Config: serverConfig(name, "debian13", fmt.Sprintf(`
  ssh_key   = "%s\n"
  autorenew = false`, testKey)),
				PlanOnly: true,
			},
			{
				// Renaming, autorenew and the reverse name change the server in place.
				Config: serverConfig(name+"-b", "debian13", fmt.Sprintf(`
  ssh_key      = %q
  autorenew    = true
  reverse_name = "irc.example.test"`, testKey)),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("njalla_server.test", plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue("njalla_server.test", tfjsonpath.New("ipv4_address"), knownvalue.NotNull()),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					sameID,
					resource.TestCheckResourceAttr("njalla_server.test", "reverse_name", "irc.example.test"),
					env.serverAt(func(s *njalla.Server) error {
						if s.Name != name+"-b" || !s.Autorenew || s.ReverseName != "irc.example.test" {
							return fmt.Errorf("at Njalla: %+v", *s)
						}
						return nil
					}),
				),
			},
			{
				// A new os reinstalls the same server: an update, not a replace.
				Config: serverConfig(name+"-b", "ubuntu2404", fmt.Sprintf(`
  ssh_key      = %q
  autorenew    = true
  reverse_name = "irc.example.test"`, testKey2)),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("njalla_server.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					sameID,
					resource.TestCheckResourceAttr("njalla_server.test", "os", "ubuntu2404"),
					env.stateMatches,
					env.serverAt(func(s *njalla.Server) error {
						if s.OS != "ubuntu2404" || s.SSHKey != testKey2 {
							return fmt.Errorf("at Njalla: %+v", *s)
						}
						return nil
					}),
					env.fakeCalls(map[string]int{"reset-server": 1, "add-server": 1}),
				),
			},
			{
				ResourceName:      "njalla_server.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// fakeCalls checks how often methods were called, on the fake only.
func (e *testEnv) fakeCalls(want map[string]int) resource.TestCheckFunc {
	return func(*terraform.State) error {
		if e.fake == nil {
			return nil
		}
		got := e.fake.Calls()
		for m, n := range want {
			if got[m] != n {
				return fmt.Errorf("%s called %d times, want %d", m, got[m], n)
			}
		}
		return nil
	}
}

// Renewing costs money, so it's off unless the configuration says so: for a
// new server the plan shows it, and taking autorenew out of the
// configuration turns it off at Njalla.
func TestServer_AutorenewDefaultsToOff(t *testing.T) {
	env := newServerEnv(t)
	name := acctest.RandomWithPrefix("tfacc")
	autorenewIs := func(want bool) resource.TestCheckFunc {
		return env.serverAt(func(s *njalla.Server) error {
			if s.Autorenew != want {
				return fmt.Errorf("autorenew at Njalla is %t, want %t", s.Autorenew, want)
			}
			return nil
		})
	}
	planned := func(a plancheck.ResourceActionType) resource.ConfigPlanChecks {
		return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction("njalla_server.test", a),
			plancheck.ExpectKnownValue("njalla_server.test", tfjsonpath.New("autorenew"), knownvalue.Bool(false)),
		}}
	}
	left := serverConfig(name, "debian13", "")
	env.run(t, resource.TestCase{
		CheckDestroy: env.serversGone,
		Steps: []resource.TestStep{
			{Config: left, ConfigPlanChecks: planned(plancheck.ResourceActionCreate), Check: autorenewIs(false)},
			{Config: serverConfig(name, "debian13", "autorenew = true"), Check: autorenewIs(true)},
			{Config: left, ConfigPlanChecks: planned(plancheck.ResourceActionUpdate), Check: autorenewIs(false)},
		},
	})
}

// A server deleted outside OpenTofu is planned again.
func TestServer_DeletedOutside(t *testing.T) {
	env := newServerEnv(t)
	cfg := serverConfig(acctest.RandomWithPrefix("tfacc"), "debian13", fmt.Sprintf("ssh_key = %q", testKey))
	var id string
	env.run(t, resource.TestCase{
		CheckDestroy: env.serversGone,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: func(s *terraform.State) error {
					id = s.RootModule().Resources["njalla_server.test"].Primary.ID
					return nil
				},
			},
			{
				PreConfig: func() {
					task, err := env.client.RemoveServer(context.Background(), id)
					if err == nil && task != "" {
						err = env.client.WaitTask(context.Background(), task, serverPoll)
					}
					if err != nil {
						t.Fatal(err)
					}
				},
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("njalla_server.test", plancheck.ResourceActionCreate),
					},
				},
			},
		},
	})
}

// When Njalla is slow to install a server, the apply still succeeds and the
// server is not tainted: an error would make the next apply delete it and
// buy another.
func TestServer_SlowInstallIsNotTainted(t *testing.T) {
	env := newTestEnv(t)
	if env.Live {
		t.Skip("needs the fake to hold the task back")
	}
	setServerTiming(t, 100*time.Millisecond, 5*time.Millisecond)
	env.fake.TaskPolls = 1 << 20
	cfg := serverConfig(acctest.RandomWithPrefix("tfacc"), "debian13", "")
	env.run(t, resource.TestCase{
		CheckDestroy: env.serversGone,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("njalla_server.test", "id"),
					resource.TestCheckResourceAttr("njalla_server.test", "ips.#", "0"),
					resource.TestCheckNoResourceAttr("njalla_server.test", "ipv4_address"),
				),
			},
			{
				// Let the destroy finish.
				PreConfig: func() { env.fake.TaskPolls = 0 },
				Config:    cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
	if n := env.fake.Calls()["add-server"]; n != 1 {
		t.Errorf("add-server called %d times, want 1", n)
	}
}

// A server made in the Njalla panel can be imported, and a configuration
// without months then has nothing to change.
func TestServer_Import(t *testing.T) {
	env := newServerEnv(t)
	if env.Live {
		t.Skip("the lifecycle test covers import against the real API")
	}
	id, task, err := env.client.AddServer(context.Background(), njalla.NewServer{Name: "panel", Type: "njalla1", OS: "debian13", SSHKey: testKey, Months: 3})
	if err != nil {
		t.Fatal(err)
	}
	if err := env.client.WaitTask(context.Background(), task, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	env.run(t, resource.TestCase{
		CheckDestroy: env.serversGone,
		Steps: []resource.TestStep{
			{
				Config:             serverConfig("panel", "debian13", fmt.Sprintf("ssh_key = %q", testKey)),
				ResourceName:       "njalla_server.test",
				ImportState:        true,
				ImportStateId:      id,
				ImportStatePersist: true,
			},
			{
				Config: serverConfig("panel", "debian13", fmt.Sprintf("ssh_key = %q", testKey)),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// Mistakes are caught at plan time, before anything is ordered.
func TestServer_Validation(t *testing.T) {
	env := newTestEnv(t)
	for name, c := range map[string]struct{ body, err string }{
		"private key": {`ssh_key = "-----BEGIN OPENSSH PRIVATE KEY-----\nb3Blbg==\n-----END OPENSSH PRIVATE KEY-----"`, `Private key in ssh_key`},
		"not a key":   {`ssh_key = "hunter2"`, `Invalid SSH key`},
		"two keys":    {fmt.Sprintf(`ssh_key = "%s\n%s"`, testKey, testKey2), `Invalid SSH key`},
		"months 0":    {`months = 0`, `between 1 and 12`},
		"months 13":   {`months = 13`, `between 1 and 12`},
	} {
		t.Run(name, func(t *testing.T) {
			env.run(t, resource.TestCase{
				Steps: []resource.TestStep{{
					Config:      serverConfig("tfacc-x", "debian13", c.body),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(c.err),
				}},
			})
		})
	}
	if env.fake != nil && env.fake.Calls()["add-server"] != 0 {
		t.Error("a server was ordered")
	}
}

// Njalla refuses a key that is cut off, and the apply says so. The server
// keeps the key it had.
func TestServer_MalformedKeyRefused(t *testing.T) {
	env := newServerEnv(t)
	if env.Live {
		t.Skip("orders a real server to see an error Njalla is known to give")
	}
	name := acctest.RandomWithPrefix("tfacc")
	cutOff := strings.Replace(testKey, " tfacc", "", 1)
	cutOff = cutOff[:len(cutOff)-4] + " tfacc"
	env.run(t, resource.TestCase{
		CheckDestroy: env.serversGone,
		Steps: []resource.TestStep{
			{Config: serverConfig(name, "debian13", fmt.Sprintf("ssh_key = %q", testKey))},
			{
				Config:      serverConfig(name, "debian13", fmt.Sprintf("ssh_key = %q", cutOff)),
				ExpectError: regexp.MustCompile(`valid\s+SSH\s+Key`),
			},
			{
				Config: serverConfig(name, "debian13", fmt.Sprintf("ssh_key = %q", testKey)),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// A larger type is an in-place edit-server; a smaller one goes through
// reset-server, because Njalla's edit-server only upgrades. Both keep the
// server's id. On the fake only: against the real API, each step changes
// what the test server costs.
func TestServer_TypeChange(t *testing.T) {
	env := newServerEnv(t)
	if env.Live {
		t.Skip("changes the type of a real server")
	}
	name := acctest.RandomWithPrefix("tfacc")
	cfg := func(typ string) string {
		return strings.Replace(serverConfig(name, "debian13", fmt.Sprintf("ssh_key = %q", testKey)),
			`type = "njalla1"`, fmt.Sprintf("type = %q", typ), 1)
	}
	var id string
	sameID := func(s *terraform.State) error {
		got := s.RootModule().Resources["njalla_server.test"].Primary.ID
		if id == "" {
			id = got
		} else if got != id {
			return fmt.Errorf("server id changed from %s to %s: it was replaced", id, got)
		}
		return nil
	}
	typeAt := func(want string) resource.TestCheckFunc {
		return env.serverAt(func(s *njalla.Server) error {
			if s.Type != want {
				return fmt.Errorf("type at Njalla is %s, want %s", s.Type, want)
			}
			return nil
		})
	}
	update := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
		plancheck.ExpectResourceAction("njalla_server.test", plancheck.ResourceActionUpdate),
	}}
	env.run(t, resource.TestCase{
		CheckDestroy: env.serversGone,
		Steps: []resource.TestStep{
			{Config: cfg("njalla2"), Check: resource.ComposeAggregateTestCheckFunc(sameID, typeAt("njalla2"), env.stateMatches)},
			{
				Config:           cfg("njalla3"),
				ConfigPlanChecks: update,
				Check: resource.ComposeAggregateTestCheckFunc(sameID, typeAt("njalla3"), env.stateMatches,
					env.fakeCalls(map[string]int{"edit-server": 1, "reset-server": 0})),
			},
			{
				Config:           cfg("njalla1"),
				ConfigPlanChecks: update,
				Check: resource.ComposeAggregateTestCheckFunc(sameID, typeAt("njalla1"), env.stateMatches,
					env.fakeCalls(map[string]int{"edit-server": 1, "reset-server": 1, "add-server": 1})),
			},
		},
	})
}

func TestIsDowngrade(t *testing.T) {
	for _, c := range []struct {
		from, to string
		want     bool
	}{
		{"njalla3", "njalla1", true},
		{"njalla1", "njalla3", false},
		{"njalla2", "njalla2", false},
		{"njalla6", "njalla10", false},
		{"njalla10", "njalla6", true},
		{"custom", "njalla1", false},
		{"njalla2", "other", false},
	} {
		if got := isDowngrade(c.from, c.to); got != c.want {
			t.Errorf("isDowngrade(%q, %q) = %v, want %v", c.from, c.to, got, c.want)
		}
	}
}
