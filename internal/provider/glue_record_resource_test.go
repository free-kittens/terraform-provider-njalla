package provider

import (
	"context"
	"fmt"
	"net/netip"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

// glueAt checks the glue record at Njalla, not just the state. An empty
// v4 and v6 means it must be gone.
func (e *testEnv) glueAt(name, v4, v6 string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		g, err := e.client.GetGlue(context.Background(), e.Domain, name)
		if err != nil {
			return err
		}
		switch {
		case v4 == "" && v6 == "" && g != nil:
			return fmt.Errorf("glue %s still exists: %+v", name, *g)
		case v4 == "" && v6 == "":
			return nil
		case g == nil:
			return fmt.Errorf("no glue %s at Njalla", name)
		case g.Address4 != v4 || !sameAddr(g.Address6, v6):
			return fmt.Errorf("glue %s = %s / %s, want %s / %s", name, g.Address4, g.Address6, v4, v6)
		}
		return nil
	}
}

func sameAddr(a, b string) bool {
	x, err1 := netip.ParseAddr(a)
	y, err2 := netip.ParseAddr(b)
	return a == b || (err1 == nil && err2 == nil && x == y)
}

func glueConfig(domain, name, body string) string {
	return fmt.Sprintf(`
resource "njalla_glue_record" "test" {
  domain = %q
  name   = %q
  %s
}
`, domain, name, body)
}

func TestGlueRecord_Lifecycle(t *testing.T) {
	env := newTestEnv(t)
	name := acctest.RandomWithPrefix("tfacc")

	env.run(t, resource.TestCase{
		CheckDestroy: env.glueAt(name, "", ""),
		Steps: []resource.TestStep{
			{
				Config: glueConfig(env.Domain, name, `
  ipv4_address = "192.0.2.53"
  ipv6_address = "2001:db8::53"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("njalla_glue_record.test", "id", env.Domain+"/"+name),
					env.glueAt(name, "192.0.2.53", "2001:db8::53"),
				),
			},
			{
				// The same address written differently is no change.
				Config: glueConfig(env.Domain, name, `
  ipv4_address = "192.0.2.53"
  ipv6_address = "2001:DB8:0::53"`),
				PlanOnly: true,
			},
			{
				// Removing ipv6_address edits the record in place and removes it at Njalla.
				Config: glueConfig(env.Domain, name, `
  ipv4_address = "192.0.2.54"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("njalla_glue_record.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: env.glueAt(name, "192.0.2.54", ""),
			},
			{
				ResourceName:      "njalla_glue_record.test",
				ImportState:       true,
				ImportStateId:     env.Domain + "/" + name,
				ImportStateVerify: true,
			},
		},
	})
}

// Njalla would overwrite an existing glue record, so creating one for a name
// that already has glue fails and leaves the existing one alone.
func TestGlueRecord_RefusesToOverwrite(t *testing.T) {
	env := newTestEnv(t)
	name := acctest.RandomWithPrefix("tfacc")
	if err := env.client.AddGlue(context.Background(), env.Domain, njalla.Glue{Name: name, Address4: "192.0.2.60"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = env.client.RemoveGlue(context.Background(), env.Domain, name) })

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config:      glueConfig(env.Domain, name, `ipv4_address = "192.0.2.61"`),
				ExpectError: regexp.MustCompile(`(?s)already has a glue record.*import`),
			},
			{
				// The existing record is untouched.
				Config:             glueConfig(env.Domain, name, `ipv4_address = "192.0.2.61"`),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
				Check:              env.glueAt(name, "192.0.2.60", ""),
			},
		},
	})
	if err := env.glueAt(name, "192.0.2.60", "")(nil); err != nil {
		t.Error(err)
	}
}

// Glue deleted outside OpenTofu is planned again.
func TestGlueRecord_DeletedOutside(t *testing.T) {
	env := newTestEnv(t)
	name := acctest.RandomWithPrefix("tfacc")
	cfg := glueConfig(env.Domain, name, `ipv4_address = "192.0.2.70"`)
	env.run(t, resource.TestCase{
		CheckDestroy: env.glueAt(name, "", ""),
		Steps: []resource.TestStep{
			{Config: cfg},
			{
				PreConfig: func() {
					if err := env.client.RemoveGlue(context.Background(), env.Domain, name); err != nil {
						t.Fatal(err)
					}
				},
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("njalla_glue_record.test", plancheck.ResourceActionCreate),
					},
				},
				Check: env.glueAt(name, "192.0.2.70", ""),
			},
		},
	})
}

// Names Njalla would store as they are, and records it would refuse, are
// refused at plan time.
func TestGlueRecord_Validation(t *testing.T) {
	env := newTestEnv(t)
	for name, c := range map[string]struct{ name, body, err string }{
		"upper case":         {"NS1", `ipv4_address = "192.0.2.1"`, `Invalid name`},
		"trailing dot":       {"ns1.", `ipv4_address = "192.0.2.1"`, `Invalid name`},
		"with the domain":    {"ns1." + env.Domain, `ipv4_address = "192.0.2.1"`, `Name includes the domain`},
		"no address":         {"ns1", ``, `No address`},
		"v6 in ipv4_address": {"ns1", `ipv4_address = "2001:db8::1"`, `must be an IPv4 address`},
		"v4 in ipv6_address": {"ns1", `ipv6_address = "192.0.2.1"`, `must be an IPv6 address`},
	} {
		t.Run(name, func(t *testing.T) {
			env.run(t, resource.TestCase{
				Steps: []resource.TestStep{{
					Config:      glueConfig(env.Domain, c.name, c.body),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(c.err),
				}},
			})
		})
	}
}
