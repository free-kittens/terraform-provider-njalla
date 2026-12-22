package provider

import (
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

// Changing the type of one njalla_record is a single edit-record call: the
// record keeps its id and the name is never without a record.
func TestRecord_ChangeTypeInPlace(t *testing.T) {
	env := newTestEnv(t)
	name := acctest.RandomWithPrefix("tfacc")
	cfg := func(typ, content string) string {
		return fmt.Sprintf(`
resource "njalla_record" "r" {
  domain  = %q
  name    = %q
  type    = %q
  content = %q
  ttl     = 300
}`, env.Domain, name, typ, content)
	}

	var id string
	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: cfg("CNAME", "target.example.test"),
				Check: func(s *terraform.State) error {
					id = s.RootModule().Resources["njalla_record.r"].Primary.ID
					return nil
				},
			},
			{
				Config: cfg("A", "192.0.2.30"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("njalla_record.r", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("njalla_record.r", "type", "A"),
					resource.TestCheckResourceAttrWith("njalla_record.r", "id", func(v string) error {
						if v != id {
							return fmt.Errorf("id changed from %s to %s", id, v)
						}
						return nil
					}),
				),
			},
			{
				// And back again.
				Config: cfg("CNAME", "target.example.test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("njalla_record.r", plancheck.ResourceActionUpdate),
					},
				},
			},
		},
	})
}

// Replacing one resource with another on the same name: OpenTofu and
// Terraform delete the old one and create the new one at the same time, and
// Njalla refuses a CNAME next to any other record. The create must wait for
// the delete instead of failing.
func TestRecord_SwapCNAMEAndA(t *testing.T) {
	env := newTestEnv(t)
	name := acctest.RandomWithPrefix("tfacc")
	cname := fmt.Sprintf(`
resource "njalla_record" "cname" {
  domain  = %q
  name    = %q
  type    = "CNAME"
  content = "target.example.test"
  ttl     = 300
}`, env.Domain, name)
	a := fmt.Sprintf(`
resource "njalla_record" "a" {
  domain  = %q
  name    = %q
  type    = "A"
  content = "192.0.2.31"
  ttl     = 300
}`, env.Domain, name)

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{Config: cname},
			{Config: a},     // CNAME to A
			{Config: cname}, // A to CNAME
		},
	})
}

// A CNAME that nobody is deleting: after waiting, the error says what to do.
func TestRecord_CNAMEConflictWithUnmanagedRecord(t *testing.T) {
	env := newTestEnv(t)
	old := cnameConflictWait
	cnameConflictWait = 2 * time.Second
	t.Cleanup(func() { cnameConflictWait = old })

	name := acctest.RandomWithPrefix("tfacc")
	env.seed(t, njalla.Record{Type: "CNAME", Name: name, Content: "target.example.test", TTL: ptr(300)})

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
resource "njalla_record" "a" {
  domain  = %q
  name    = %q
  type    = "A"
  content = "192.0.2.32"
  ttl     = 300
}`, env.Domain, name),
			ExpectError: regexp.MustCompile(`(?s)You\s+can\s+not\s+have\s+both\s+CNAME\s+and\s+A\s+records.*Njalla\s+refuses\s+a\s+CNAME`),
		}},
	})
}
