package provider

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// A Dynamic record's key is made by Njalla, kept through edits, and only
// found in the sensitive update_key and update_url, never in content.
func TestRecord_Dynamic(t *testing.T) {
	env := newTestEnv(t)
	name := acctest.RandomWithPrefix("tfacc")
	renamed := name + "-r"
	cfg := func(typ, name, extra string) string {
		return fmt.Sprintf(`
resource "njalla_record" "d" {
  domain = %q
  name   = %q
  type   = %q
  %s
}`, env.Domain, name, typ, extra)
	}
	const addr = "njalla_record.d"

	var id, key string
	remember := func(s *terraform.State) error {
		a := s.RootModule().Resources[addr].Primary.Attributes
		id, key = a["id"], a["update_key"]
		return nil
	}
	sameKey := resource.TestCheckResourceAttrWith(addr, "update_key", func(v string) error {
		if v != key {
			return fmt.Errorf("update key changed")
		}
		return nil
	})
	urlFor := func(name string) resource.TestCheckFunc {
		return resource.TestCheckResourceAttrWith(addr, "update_url", func(v string) error {
			if !strings.Contains(v, "h="+name+"."+env.Domain+"&") || !strings.Contains(v, "k="+key) {
				return fmt.Errorf("update_url doesn't contain the name %s and the key", name)
			}
			return nil
		})
	}

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: cfg("Dynamic", name, ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					remember,
					resource.TestCheckResourceAttr(addr, "type", "Dynamic"),
					resource.TestCheckNoResourceAttr(addr, "content"),
					resource.TestCheckResourceAttr(addr, "ttl", "10800"),
					resource.TestMatchResourceAttr(addr, "update_key", regexp.MustCompile(`^\S{8,}$`)),
					func(s *terraform.State) error { return urlFor(name)(s) },
				),
			},
			{
				// A TTL change keeps the key and the URL, so both are known in the plan.
				Config: cfg("Dynamic", name, "ttl = 60"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(addr, tfjsonpath.New("update_key"), knownvalue.NotNull()),
						plancheck.ExpectKnownValue(addr, tfjsonpath.New("update_url"), knownvalue.NotNull()),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "ttl", "60"),
					resource.TestCheckResourceAttrPtr(addr, "id", &id),
					sameKey,
				),
			},
			{
				// A rename keeps the key; the URL contains the name, so it changes.
				Config: cfg("Dynamic", renamed, "ttl = 60"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate),
						plancheck.ExpectUnknownValue(addr, tfjsonpath.New("update_url")),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPtr(addr, "id", &id),
					sameKey,
					func(s *terraform.State) error { return urlFor(renamed)(s) },
				),
			},
			{
				ResourceName:      addr,
				ImportState:       true,
				ImportStateId:     env.Domain + "/Dynamic/" + renamed,
				ImportStateVerify: true,
			},
			{
				// Out of Dynamic: edited in place, and the key is gone.
				Config: cfg("A", renamed, `content = "192.0.2.40"
  ttl     = 60`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPtr(addr, "id", &id),
					resource.TestCheckNoResourceAttr(addr, "update_key"),
					resource.TestCheckNoResourceAttr(addr, "update_url"),
				),
			},
			{
				// Into Dynamic: Njalla refuses that for an existing record, so
				// it is replaced, and the new record gets a new key.
				Config: cfg("Dynamic", renamed, "ttl = 60"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr, plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "type", "Dynamic"),
					resource.TestMatchResourceAttr(addr, "update_key", regexp.MustCompile(`^\S{8,}$`)),
				),
			},
		},
	})
}

func TestRecord_DynamicContentRefused(t *testing.T) {
	env := newTestEnv(t)
	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
resource "njalla_record" "d" {
  domain  = %q
  name    = "tfacc-dyn"
  type    = "Dynamic"
  content = "0123456789abcdef"
}`, env.Domain),
			ExpectError: regexp.MustCompile(`Dynamic records don't have content`),
		}},
	})
}

// The data source must not show the key in content or raw_content, which
// aren't sensitive.
func TestRecordsDataSource_DynamicKeyHidden(t *testing.T) {
	env := newTestEnv(t)
	name := acctest.RandomWithPrefix("tfacc")
	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
resource "njalla_record" "d" {
  domain = %[1]q
  name   = %[2]q
  type   = "Dynamic"
}

data "njalla_records" "d" {
  domain     = %[1]q
  type       = "Dynamic"
  name       = %[2]q
  depends_on = [njalla_record.d]
}`, env.Domain, name),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.njalla_records.d", "records.#", "1"),
				resource.TestCheckNoResourceAttr("data.njalla_records.d", "records.0.content"),
				resource.TestCheckNoResourceAttr("data.njalla_records.d", "records.0.raw_content"),
				resource.TestCheckResourceAttrPair("data.njalla_records.d", "records.0.update_key", "njalla_record.d", "update_key"),
				resource.TestCheckResourceAttrPair("data.njalla_records.d", "records.0.update_url", "njalla_record.d", "update_url"),
			),
		}},
	})
}
