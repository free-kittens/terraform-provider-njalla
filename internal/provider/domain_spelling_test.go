package provider

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Example.com. and example.com are the same domain. Every resource with a
// domain takes both, and changing one into the other is no change: it must
// not delete a record and create it again. Only on the fake, which, unlike
// a person, refuses a domain that isn't spelled exactly as it has it.
func TestDomainSpelling(t *testing.T) {
	env := newTestEnv(t)
	if env.Live {
		t.Skip("the spelling sent to Njalla is checked on the fake")
	}
	cfg := func(domain, ns2 string) string {
		return fmt.Sprintf(`
resource "njalla_domain_settings" "test" {
  domain          = %[1]q
  mail_forwarding = true
  nameservers     = ["ns1.desec.io", %[3]q]
}

resource "njalla_record" "test" {
  domain  = %[1]q
  name    = "tfacc-spelling"
  type    = "A"
  content = "192.0.2.80"
}

resource "njalla_glue_record" "test" {
  domain       = %[1]q
  name         = "tfacc-spelling"
  ipv4_address = "192.0.2.81"
}

resource "njalla_email_forward" "test" {
  domain     = %[1]q
  from       = "tfacc-spelling"
  to         = "tfacc@example.com"
  depends_on = [njalla_domain_settings.test]
}

resource "njalla_dnssec_record" "test" {
  domain      = %[1]q
  algorithm   = 13
  digest_type = 2
  digest      = %[2]q
  key_tag     = 1
  depends_on  = [njalla_domain_settings.test]
}

data "njalla_records" "test" {
  domain     = %[1]q
  name       = "tfacc-spelling"
  depends_on = [njalla_record.test]
}
`, domain, strings.Repeat("ab", 32), ns2)
	}
	upper := strings.ToUpper(env.Domain) + "."
	importStep := func(name string, id func(*terraform.ResourceState) string) resource.TestStep {
		return resource.TestStep{
			ResourceName: name, ImportState: true, ImportStateVerify: true,
			ImportStateIdFunc: func(s *terraform.State) (string, error) {
				return upper + "/" + id(s.RootModule().Resources[name]), nil
			},
			// The state has the domain as it was first written.
			ImportStateVerifyIgnore: []string{"domain"},
			ImportStateCheck: func(states []*terraform.InstanceState) error {
				for _, s := range states {
					if d := s.Attributes["domain"]; d != env.Domain {
						return fmt.Errorf("imported domain is %q, want %q", d, env.Domain)
					}
				}
				return nil
			},
		}
	}
	byID := func(r *terraform.ResourceState) string { return r.Primary.ID }
	spelling := func(*terraform.ResourceState) string { return "tfacc-spelling" }

	env.run(t, resource.TestCase{
		CheckDestroy: func(*terraform.State) error {
			for _, r := range env.fake.Records(env.Domain) {
				if r.Name == "tfacc-spelling" {
					return fmt.Errorf("the record still exists")
				}
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: cfg(upper, "ns2.desec.org"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.njalla_records.test", "records.#", "1"),
					resource.TestCheckResourceAttrWith("data.njalla_records.test", "records.0.import_id", func(v string) error {
						if !strings.HasPrefix(v, env.Domain+"/") {
							return fmt.Errorf("import_id is %q", v)
						}
						return nil
					}),
				),
			},
			// In capitals, the second name server also sorts before the first.
			{Config: cfg(env.Domain, "NS2.DESEC.ORG."), PlanOnly: true},
			importStep("njalla_record.test", byID),
			importStep("njalla_dnssec_record.test", byID),
			importStep("njalla_glue_record.test", spelling),
			importStep("njalla_email_forward.test", spelling),
		},
	})
}
