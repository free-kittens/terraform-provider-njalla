package provider

import (
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Values that change over time, such as expiry, are only checked for their
// form, so the same test runs against the real API.
func TestDomainDataSource(t *testing.T) {
	env := newTestEnv(t)

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
data "njalla_domain" "test" {
  name = %q
}

# Case and a trailing dot are ignored.
data "njalla_domain" "upper" {
  name = "${upper(%[1]q)}."
}
`, env.Domain),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.njalla_domain.test", "id", env.Domain),
				resource.TestCheckResourceAttr("data.njalla_domain.test", "status", "active"),
				resource.TestCheckResourceAttrWith("data.njalla_domain.test", "expiry", func(v string) error {
					_, err := time.Parse(time.RFC3339, v)
					return err
				}),
				resource.TestCheckResourceAttrSet("data.njalla_domain.test", "autorenew"),
				resource.TestCheckResourceAttrSet("data.njalla_domain.test", "mail_forwarding"),
				resource.TestCheckResourceAttrSet("data.njalla_domain.test", "dnssec_enabled"),
				resource.TestCheckResourceAttrSet("data.njalla_domain.test", "dnssec_type"),
				resource.TestMatchResourceAttr("data.njalla_domain.test", "max_nameservers", regexp.MustCompile(`^[1-9][0-9]*$`)),
				resource.TestCheckResourceAttrPair("data.njalla_domain.upper", "id", "data.njalla_domain.test", "id"),
				resource.TestCheckResourceAttrPair("data.njalla_domain.upper", "expiry", "data.njalla_domain.test", "expiry"),
			),
		}},
	})
}

func TestDomainDataSource_NotInAccount(t *testing.T) {
	env := newTestEnv(t)
	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{{
			Config: `
data "njalla_domain" "other" {
  name = "tfacc-not-in-this-account.test"
}
`,
			ExpectError: regexp.MustCompile(`Reading Njalla domain failed`),
		}},
	})
}

func TestDomainsDataSource(t *testing.T) {
	env := newTestEnv(t)
	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{{
			Config: `
data "njalla_domains" "all" {}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.njalla_domains.all", "id", "domains"),
				resource.TestCheckTypeSetElemNestedAttrs("data.njalla_domains.all", "domains.*", map[string]string{
					"name":   env.Domain,
					"status": "active",
				}),
			),
		}},
	})
}
