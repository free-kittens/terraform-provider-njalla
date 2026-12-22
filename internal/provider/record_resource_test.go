package provider

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

func ptr(v int64) *int64 { return &v }

func importID(addr string, f func(attrs map[string]string) string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[addr]
		if !ok {
			return "", fmt.Errorf("%s not in state", addr)
		}
		return f(rs.Primary.Attributes), nil
	}
}

func TestRecord_A(t *testing.T) {
	env := newTestEnv(t)
	name := acctest.RandomWithPrefix("tfacc")
	cfg := func(ip string, ttl int) string {
		return fmt.Sprintf(`
resource "njalla_record" "test" {
  domain  = %q
  name    = %q
  type    = "A"
  content = %q
  ttl     = %d
}`, env.Domain, name, ip, ttl)
	}

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: cfg("192.0.2.10", 300),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("njalla_record.test", "id"),
					resource.TestCheckResourceAttr("njalla_record.test", "content", "192.0.2.10"),
					resource.TestCheckResourceAttr("njalla_record.test", "ttl", "300"),
				),
			},
			{
				// A changed value is edited in place, not replaced.
				Config: cfg("192.0.2.11", 900),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("njalla_record.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr("njalla_record.test", "content", "192.0.2.11"),
			},
			{
				ResourceName:      "njalla_record.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: importID("njalla_record.test", func(a map[string]string) string {
					return a["domain"] + "/" + a["id"]
				}),
			},
			{
				// Import by type and name: no need to look up Njalla's id.
				ResourceName:      "njalla_record.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateId:     env.Domain + "/A/" + name,
			},
		},
	})
}

func TestRecord_SRV(t *testing.T) {
	env := newTestEnv(t)
	name := "_" + acctest.RandomWithPrefix("tfacc") + "._tcp"
	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "njalla_record" "srv" {
  domain   = %q
  name     = %q
  type     = "SRV"
  content  = "imap.%s"
  priority = 0
  weight   = 1
  port     = 993
  ttl      = 3600
}`, env.Domain, name, env.Domain),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("njalla_record.srv", "priority", "0"),
					resource.TestCheckResourceAttr("njalla_record.srv", "weight", "1"),
					resource.TestCheckResourceAttr("njalla_record.srv", "port", "993"),
				),
			},
			{
				ResourceName:      "njalla_record.srv",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateId:     env.Domain + "/SRV/" + name,
			},
		},
	})
}

// An MX record stored with a trailing dot, imported into code written
// without one, must give an empty plan.
func TestRecord_ImportMXWithTrailingDot(t *testing.T) {
	env := newTestEnv(t)
	name := acctest.RandomWithPrefix("tfacc")
	env.seed(t, njalla.Record{Type: "MX", Name: name, Content: "mail." + env.Domain + ".", Prio: ptr(10), TTL: ptr(3600)})

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
import {
  to = njalla_record.mx
  id = "%[1]s/MX/%[2]s"
}

resource "njalla_record" "mx" {
  domain   = %[1]q
  name     = %[2]q
  type     = "MX"
  content  = "mail.%[1]s"
  priority = 10
  ttl      = 3600
}`, env.Domain, name),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("njalla_record.mx", plancheck.ResourceActionNoop),
				},
			},
		}},
	})
}

// A TXT record stored with literal quotes, imported into code written
// without them, must give an empty plan.
func TestRecord_ImportQuotedTXT(t *testing.T) {
	env := newTestEnv(t)
	name := acctest.RandomWithPrefix("tfacc")
	env.seed(t, njalla.Record{Type: "TXT", Name: name, Content: `"v=spf1 include:spf.example.test -all"`, TTL: ptr(3600)})

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
import {
  to = njalla_record.spf
  id = "%[1]s/TXT/%[2]s"
}

resource "njalla_record" "spf" {
  domain  = %[1]q
  name    = %[2]q
  type    = "TXT"
  content = "v=spf1 include:spf.example.test -all"
  ttl     = 3600
}`, env.Domain, name),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("njalla_record.spf", plancheck.ResourceActionNoop),
				},
			},
		}},
	})
}

// A record deleted in the Njalla panel is created again on the next apply.
func TestRecord_DeletedOutside(t *testing.T) {
	env := newTestEnv(t)
	name := acctest.RandomWithPrefix("tfacc")
	cfg := fmt.Sprintf(`
resource "njalla_record" "test" {
  domain  = %q
  name    = %q
  type    = "CNAME"
  content = "target.example.test"
}`, env.Domain, name)

	var id string
	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: func(s *terraform.State) error {
					id = s.RootModule().Resources["njalla_record.test"].Primary.ID
					return nil
				},
			},
			{
				PreConfig: func() {
					if err := env.client.RemoveRecord(context.Background(), env.Domain, id); err != nil {
						t.Fatalf("removing record: %v", err)
					}
				},
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("njalla_record.test", plancheck.ResourceActionCreate),
					},
				},
			},
		},
	})
}

// A record on the domain itself uses the name "@", and Njalla returns it as
// "@". The import id includes the content, because a test domain may have
// other TXT records at the apex.
func TestRecord_Apex(t *testing.T) {
	env := newTestEnv(t)
	content := acctest.RandomWithPrefix("tfacc")
	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "njalla_record" "apex" {
  domain  = %q
  name    = "@"
  type    = "TXT"
  content = %q
  ttl     = 300
}`, env.Domain, content),
				Check: resource.TestCheckResourceAttr("njalla_record.apex", "name", "@"),
			},
			{
				ResourceName:      "njalla_record.apex",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateId:     env.Domain + "/TXT/@/" + content,
			},
		},
	})
}

func TestRecord_EmptyNameRefused(t *testing.T) {
	env := newTestEnv(t)
	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
resource "njalla_record" "bad" {
  domain  = %q
  name    = ""
  type    = "TXT"
  content = "x"
}`, env.Domain),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`string length must be at least 1`),
		}},
	})
}

func TestRecord_Validation(t *testing.T) {
	env := newTestEnv(t)
	cases := map[string]struct {
		body string
		err  string
	}{
		"MX without priority": {`type = "MX"
  content = "mail.example.test"`, `MX records need\s+priority`},
		"A with port": {`type = "A"
  content = "192.0.2.1"
  port    = 80`, `A records don't have\s+port`},
		"unknown type": {`type = "SPF"
  content = "x"`, `value must be one of`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			env.run(t, resource.TestCase{
				Steps: []resource.TestStep{{
					Config: fmt.Sprintf(`
resource "njalla_record" "bad" {
  domain = %q
  name   = "bad"
  %s
}`, env.Domain, tc.body),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(tc.err),
				}},
			})
		})
	}
}
