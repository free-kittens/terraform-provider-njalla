package provider

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

func TestRecordsDataSource_Filters(t *testing.T) {
	env := newTestEnv(t)
	n1 := acctest.RandomWithPrefix("tfacc")
	n2 := acctest.RandomWithPrefix("tfacc")

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
resource "njalla_record" "a1" {
  domain  = %[1]q
  name    = %[2]q
  type    = "A"
  content = "192.0.2.20"
  ttl     = 300
}

resource "njalla_record" "mx1" {
  domain   = %[1]q
  name     = %[2]q
  type     = "MX"
  content  = "mail.%[1]s."
  priority = 10
  ttl      = 300
}

resource "njalla_record" "a2" {
  domain  = %[1]q
  name    = %[3]q
  type    = "A"
  content = "192.0.2.21"
  ttl     = 300
}

# Type and name.
data "njalla_records" "a1" {
  domain = %[1]q
  type   = "A"
  name   = njalla_record.a1.name
}

# Name only: both records on n1.
data "njalla_records" "n1" {
  domain     = %[1]q
  name       = %[2]q
  depends_on = [njalla_record.a1, njalla_record.mx1]
}

# Name in another case and with a trailing dot.
data "njalla_records" "n2" {
  domain = %[1]q
  name   = "${upper(njalla_record.a2.name)}."
}

data "njalla_records" "none" {
  domain = %[1]q
  name   = "tfacc-does-not-exist"
}
`, env.Domain, n1, n2),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.njalla_records.a1", "id", env.Domain),
				resource.TestCheckResourceAttr("data.njalla_records.a1", "records.#", "1"),
				resource.TestCheckResourceAttrPair("data.njalla_records.a1", "records.0.id", "njalla_record.a1", "id"),
				resource.TestCheckResourceAttr("data.njalla_records.a1", "records.0.content", "192.0.2.20"),
				resource.TestCheckResourceAttr("data.njalla_records.a1", "records.0.ttl", "300"),
				resource.TestCheckResourceAttrWith("data.njalla_records.a1", "records.0.import_id", func(v string) error {
					if !strings.HasPrefix(v, env.Domain+"/") {
						return fmt.Errorf("import_id %q doesn't start with %s/", v, env.Domain)
					}
					return nil
				}),

				resource.TestCheckResourceAttr("data.njalla_records.n1", "records.#", "2"),
				// The MX was written with a trailing dot: content is canonical,
				// raw_content as stored.
				resource.TestCheckTypeSetElemNestedAttrs("data.njalla_records.n1", "records.*", map[string]string{
					"type":        "MX",
					"content":     "mail." + env.Domain,
					"raw_content": "mail." + env.Domain + ".",
					"priority":    "10",
				}),

				resource.TestCheckResourceAttr("data.njalla_records.n2", "records.#", "1"),
				resource.TestCheckResourceAttrPair("data.njalla_records.n2", "records.0.id", "njalla_record.a2", "id"),

				resource.TestCheckResourceAttr("data.njalla_records.none", "records.#", "0"),
			),
		}},
	})
}

// The values are in the same canonical form an import stores, so they can be
// copied into njalla_record and imported with an empty plan, even when Njalla
// stores them with a trailing dot. The docs show the same pattern with
// for_each, which the testing library can't read, so here it is spelled out.
func TestRecordsDataSource_AdoptWithImportBlocks(t *testing.T) {
	env := newTestEnv(t)
	name := acctest.RandomWithPrefix("tfacc")
	env.seed(t, njalla.Record{Type: "MX", Name: name, Content: "mx1." + env.Domain + ".", Prio: ptr(10), TTL: ptr(3600)})
	env.seed(t, njalla.Record{Type: "MX", Name: name, Content: "mx2." + env.Domain + ".", Prio: ptr(20), TTL: ptr(3600)})

	resources := ""
	for i := range 2 {
		resources += fmt.Sprintf(`
import {
  to = njalla_record.mx%[1]d
  id = data.njalla_records.mx.records[%[1]d].import_id
}

resource "njalla_record" "mx%[1]d" {
  domain   = %[2]q
  name     = data.njalla_records.mx.records[%[1]d].name
  type     = "MX"
  content  = data.njalla_records.mx.records[%[1]d].content
  priority = data.njalla_records.mx.records[%[1]d].priority
  ttl      = data.njalla_records.mx.records[%[1]d].ttl
}
`, i, env.Domain)
	}

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
data "njalla_records" "mx" {
  domain = %q
  type   = "MX"
  name   = %q
}
`, env.Domain, name) + resources,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("njalla_record.mx0", plancheck.ResourceActionNoop),
					plancheck.ExpectResourceAction("njalla_record.mx1", plancheck.ResourceActionNoop),
				},
			},
		}},
	})
}
