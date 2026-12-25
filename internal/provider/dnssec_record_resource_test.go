package provider

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

// outsideNameservers are deSEC's. Njalla only takes DNSSEC records for a
// domain with name servers outside Njalla, so the tests point the test
// domain there for a while. Nothing uses the test domain, and resetDomain
// puts Njalla's back.
var outsideNameservers = []string{"ns1.desec.io", "ns2.desec.org"}

func dnssecConfig(domain string, keyTag int, digest string) string {
	return fmt.Sprintf(`
resource "njalla_domain_settings" "test" {
  domain      = %[1]q
  nameservers = [%[2]q, %[3]q]
}

resource "njalla_dnssec_record" "test" {
  domain      = %[1]q
  algorithm   = 13
  digest_type = 2
  digest      = %[4]q
  key_tag     = %[5]d

  depends_on = [njalla_domain_settings.test]
}
`, domain, outsideNameservers[0], outsideNameservers[1], digest, keyTag)
}

// dnssecCount checks how many DNSSEC records the domain has at Njalla.
func (e *testEnv) dnssecCount(want int) resource.TestCheckFunc {
	return func(*terraform.State) error {
		list, err := e.client.ListDNSSEC(context.Background(), e.Domain)
		if err != nil {
			return err
		}
		if len(list) != want {
			return fmt.Errorf("%d DNSSEC records at Njalla, want %d", len(list), want)
		}
		return nil
	}
}

func TestDNSSECRecord_Lifecycle(t *testing.T) {
	env := newTestEnv(t)
	env.resetDomain(t)
	digest := strings.Repeat("ab", 32)

	env.run(t, resource.TestCase{
		CheckDestroy: env.dnssecCount(0),
		Steps: []resource.TestStep{
			{
				Config: dnssecConfig(env.Domain, 12345, digest),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("njalla_dnssec_record.test", "id"),
					resource.TestCheckResourceAttr("njalla_dnssec_record.test", "digest", digest),
					env.dnssecCount(1),
				),
			},
			{
				// A digest in upper case is the same digest.
				Config:   dnssecConfig(env.Domain, 12345, strings.ToUpper(digest)),
				PlanOnly: true,
			},
			{
				ResourceName:      "njalla_dnssec_record.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return env.Domain + "/" + s.RootModule().Resources["njalla_dnssec_record.test"].Primary.ID, nil
				},
			},
			{
				// Njalla can't edit a DNSSEC record, so a change replaces it.
				Config: dnssecConfig(env.Domain, 4242, digest),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("njalla_dnssec_record.test", plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("njalla_dnssec_record.test", "key_tag", "4242"),
					env.dnssecCount(1),
				),
			},
		},
	})
}

// Going back to Njalla's name servers deletes the DNSSEC records. The next
// plan creates the record again instead of failing.
func TestDNSSECRecord_GoneAfterNameserverSwitch(t *testing.T) {
	env := newTestEnv(t)
	env.resetDomain(t)
	cfg := dnssecConfig(env.Domain, 12345, strings.Repeat("cd", 32))

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{Config: cfg},
			{
				PreConfig: func() {
					for _, ns := range [][]string{{}, outsideNameservers} {
						if err := env.editDomain(njalla.DomainChanges{Nameservers: &ns}); err != nil {
							t.Fatal(err)
						}
					}
				},
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("njalla_dnssec_record.test", plancheck.ResourceActionCreate),
					},
				},
				Check: env.dnssecCount(1),
			},
			{
				// Left on Njalla's name servers, list-dnssec is refused. The
				// refresh must not fail: the record is gone, so the plan
				// creates it again.
				PreConfig: func() {
					empty := []string{}
					if err := env.editDomain(njalla.DomainChanges{Nameservers: &empty}); err != nil {
						t.Fatal(err)
					}
				},
				Config:             cfg,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// With Njalla's own name servers, Njalla refuses DNSSEC records, and the
// error says what to do instead. Nothing is created.
func TestDNSSECRecord_NjallaNameservers(t *testing.T) {
	env := newTestEnv(t)
	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
resource "njalla_dnssec_record" "test" {
  domain      = %q
  algorithm   = 13
  digest_type = 2
  digest      = %q
  key_tag     = 1
}
`, env.Domain, strings.Repeat("ef", 32)),
			ExpectError: regexp.MustCompile(`(?s)custom name servers.*njalla_domain_settings`),
		}},
	})
}

// What Njalla would drop without an error is refused at plan time.
func TestDNSSECRecord_Validation(t *testing.T) {
	env := newTestEnv(t)
	cases := map[string]struct{ body, err string }{
		"short digest":   {`digest_type = 2` + "\n" + `digest = "abcd"` + "\n" + `key_tag = 1`, `Wrong digest length`},
		"not hex":        {`digest_type = 1` + "\n" + `digest = "` + strings.Repeat("zz", 20) + `"` + "\n" + `key_tag = 1`, `hexadecimal`},
		"no key tag":     {`digest_type = 2` + "\n" + `digest = "` + strings.Repeat("ab", 32) + `"`, `Missing DS field`},
		"digest and key": {`digest_type = 2` + "\n" + `digest = "` + strings.Repeat("ab", 32) + `"` + "\n" + `key_tag = 1` + "\n" + `public_key = "abc"`, `Digest and public key together`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			env.run(t, resource.TestCase{
				Steps: []resource.TestStep{{
					Config: fmt.Sprintf(`
resource "njalla_dnssec_record" "test" {
  domain    = %q
  algorithm = 13
  %s
}
`, env.Domain, c.body),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(c.err),
				}},
			})
		})
	}
}
