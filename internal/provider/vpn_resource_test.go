package provider

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// A real VPN costs money, so against the real API the VPN test only runs
// with NJALLA_TEST_VPN=1, one VPN per run. CI never sets it.
func vpnEnv(t *testing.T) *testEnv {
	env := newTestEnv(t)
	if env.Live && os.Getenv("NJALLA_TEST_VPN") != "1" {
		t.Skip("buys a VPN: set NJALLA_TEST_VPN=1 to run it against the real API")
	}
	return env
}

// otherVPNs returns the VPNs the tests didn't make, by id.
func (e *testEnv) otherVPNs(t *testing.T) map[string]bool {
	t.Helper()
	list, err := e.client.ListVPNs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, v := range list {
		if !strings.HasPrefix(v.Name, "tfacc-") {
			out[v.ID] = true
		}
	}
	return out
}

// vpnGone checks the test's VPN is gone and every other VPN is still there.
func (e *testEnv) vpnGone(t *testing.T, others map[string]bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		now := e.otherVPNs(t)
		for id := range others {
			if !now[id] {
				return fmt.Errorf("a VPN the tests didn't make is gone: %s", id)
			}
		}
		list, err := e.client.ListVPNs(context.Background())
		if err != nil {
			return err
		}
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "njalla_vpn" {
				continue
			}
			for _, v := range list {
				if v.ID == rs.Primary.ID {
					return fmt.Errorf("VPN %s (%s) still exists", v.Name, v.ID)
				}
			}
		}
		return nil
	}
}

// vpnAt checks the VPN at Njalla has the name, and logs whether its
// configuration holds a private key, without printing the configuration.
func (e *testEnv) vpnAt(t *testing.T, name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := s.RootModule().Resources["njalla_vpn.test"]
		v, err := e.client.GetVPN(context.Background(), rs.Primary.ID)
		if err != nil {
			return err
		}
		if v.Name != name {
			return fmt.Errorf("VPN name at Njalla = %q, want %q", v.Name, name)
		}
		t.Logf("VPN %s: status %q, expiry %q, autorenew %v, config %d characters, private key: %s",
			v.Name, v.Status, v.Expiry, v.Autorenew, len(v.WireGuard), privateKeyShape(v.WireGuard))
		if v.Autorenew {
			return fmt.Errorf("the test VPN has autorenew on")
		}
		return nil
	}
}

// privateKeyShape describes the configuration's PrivateKey line without
// showing the key: whether there is one, and whether it is a real key.
func privateKeyShape(conf string) string {
	for _, line := range strings.Split(conf, "\n") {
		k, val, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) != "PrivateKey" {
			continue
		}
		val = strings.TrimSpace(val)
		b, err := base64.StdEncoding.DecodeString(val)
		return fmt.Sprintf("a %d-character value, a 32-byte key: %v", len(val), err == nil && len(b) == 32)
	}
	return "none"
}

// A WireGuard public key made for these tests. Nobody holds its private key.
const testWireGuardKey = "xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg="

func vpnConfig(name, extra string) string {
	return fmt.Sprintf(`
resource "njalla_vpn" "test" {
  name = %q
  %s
}
`, name, extra)
}

// One VPN goes through the whole life cycle: bought, renamed, given a
// public key, imported, deleted.
func TestVPN_Lifecycle(t *testing.T) {
	env := vpnEnv(t)
	others := env.otherVPNs(t)
	name := acctest.RandomWithPrefix("tfacc")
	env.run(t, resource.TestCase{
		CheckDestroy: env.vpnGone(t, others),
		Steps: []resource.TestStep{
			{
				Config: vpnConfig(name, ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestMatchResourceAttr("njalla_vpn.test", "id", regexp.MustCompile(`^\S+$`)),
					resource.TestCheckResourceAttr("njalla_vpn.test", "autorenew", "false"),
					resource.TestCheckResourceAttrSet("njalla_vpn.test", "expiry"),
					resource.TestCheckResourceAttrSet("njalla_vpn.test", "wireguard_config"),
					env.vpnAt(t, name),
				),
			},
			{
				// Renaming and setting the key edit the VPN in place.
				Config: vpnConfig(name+"-b", `public_key = "`+testWireGuardKey+`"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("njalla_vpn.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("njalla_vpn.test", "public_key", testWireGuardKey),
					env.vpnAt(t, name+"-b"),
				),
			},
			{
				ResourceName:      "njalla_vpn.test",
				ImportState:       true,
				ImportStateVerify: true,
				// Njalla doesn't return the public key.
				ImportStateVerifyIgnore: []string{"public_key"},
			},
		},
	})
}

func TestVPN_Validation(t *testing.T) {
	env := newTestEnv(t)
	for name, key := range map[string]string{
		"not base64": "not a key",
		"too short":  "c2hvcnQ=",
	} {
		t.Run(name, func(t *testing.T) {
			env.run(t, resource.TestCase{
				CheckDestroy: func(*terraform.State) error { return nil },
				Steps: []resource.TestStep{{
					Config:      vpnConfig("tfacc-v", `public_key = "`+key+`"`),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(`Invalid WireGuard key`),
				}},
			})
		})
	}
}
