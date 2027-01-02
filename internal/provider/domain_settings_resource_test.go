package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

// njallaNameservers are the name servers Njalla gives its domains. Setting
// them as custom ones changes nothing in practice, so the tests can use
// them on the real test domain.
var njallaNameservers = []string{"1-you.njalla.no", "2-can.njalla.in", "3-get.njalla.fo"}

// resetDomain puts the test domain back to Njalla's defaults when the test
// ends, since destroying njalla_domain_settings leaves the settings alone.
func (e *testEnv) resetDomain(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		// Remove DNSSEC records first: going back to Njalla's name servers
		// deletes them at Njalla at once, but at the registry only minutes
		// later, and until then the domain fails validation.
		if list, err := e.client.ListDNSSEC(context.Background(), e.Domain); err == nil {
			for _, r := range list {
				if err := e.client.RemoveDNSSEC(context.Background(), e.Domain, r.ID); err != nil {
					t.Errorf("removing DNSSEC record %s: %v", r.ID, err)
				}
			}
		}
		f, tr := false, true
		empty := []string{}
		if err := e.editDomain(njalla.DomainChanges{
			MailForwarding: &f, DNSSEC: &f, Lock: &tr, Nameservers: &empty,
		}); err != nil {
			t.Errorf("resetting %s: %v", e.Domain, err)
		}
	})
}

// editDomain changes the test domain behind the provider's back. A name
// server change waits for the registry, and Njalla sometimes gives up on it
// with "-32000 Server error"; setting the same values again is safe, so the
// tests retry instead of failing on Njalla's bad moment.
func (e *testEnv) editDomain(ch njalla.DomainChanges) error {
	var err error
	for attempt := range 3 {
		if attempt > 0 {
			time.Sleep(10 * time.Second)
		}
		var apiErr *njalla.Error
		if _, err = e.client.EditDomain(context.Background(), e.Domain, ch); err == nil || !errors.As(err, &apiErr) || apiErr.Code != -32000 {
			return err
		}
	}
	return err
}

// domainHas checks the domain at Njalla, not just the state.
func (e *testEnv) domainHas(mail, dnssec, locked bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		d, err := e.client.GetDomain(context.Background(), e.Domain)
		if err != nil {
			return err
		}
		got := [3]bool{*d.MailForwarding, *d.DNSSECEnabled, d.Locked != nil && *d.Locked}
		if want := [3]bool{mail, dnssec, locked}; got != want {
			return fmt.Errorf("mail forwarding, dnssec, locked = %v, want %v", got, want)
		}
		return nil
	}
}

func TestDomainSettings_Lifecycle(t *testing.T) {
	env := newTestEnv(t)
	env.resetDomain(t)
	cfg := func(dnssec, locked bool) string {
		return fmt.Sprintf(`
resource "njalla_domain_settings" "test" {
  domain = %q
  dnssec = %t
  locked = %t
}
`, env.Domain, dnssec, locked)
	}

	env.run(t, resource.TestCase{
		CheckDestroy: env.domainHas(false, false, true), // left as the last step had it
		Steps: []resource.TestStep{
			{
				Config: cfg(true, false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("njalla_domain_settings.test", "id", env.Domain),
					resource.TestCheckResourceAttr("njalla_domain_settings.test", "dnssec", "true"),
					resource.TestCheckResourceAttr("njalla_domain_settings.test", "locked", "false"),
					// Not set, so read and left alone.
					resource.TestCheckResourceAttr("njalla_domain_settings.test", "mail_forwarding", "false"),
					resource.TestCheckNoResourceAttr("njalla_domain_settings.test", "nameservers"),
					env.domainHas(false, true, false),
				),
			},
			{
				Config: cfg(false, true),
				Check:  env.domainHas(false, false, true),
			},
			{
				ResourceName:                         "njalla_domain_settings.test",
				ImportState:                          true,
				ImportStateId:                        env.Domain,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "domain",
			},
		},
	})
}

// Mail forwarding replaces the domain's MX records on @ with Njalla's.
func TestDomainSettings_MailForwarding(t *testing.T) {
	env := newTestEnv(t)
	env.resetDomain(t)
	cfg := func(on bool) string {
		return fmt.Sprintf(`
resource "njalla_domain_settings" "test" {
  domain          = %[1]q
  mail_forwarding = %[2]t
}

data "njalla_records" "mx" {
  domain     = %[1]q
  type       = "MX"
  name       = "@"
  depends_on = [njalla_domain_settings.test]
}
`, env.Domain, on)
	}
	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: cfg(true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("njalla_domain_settings.test", "mail_forwarding", "true"),
					resource.TestCheckResourceAttr("data.njalla_records.mx", "records.#", "1"),
					resource.TestCheckResourceAttr("data.njalla_records.mx", "records.0.content", "mail"),
					env.domainHas(true, false, true),
				),
			},
			{
				Config: cfg(false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.njalla_records.mx", "records.#", "0"),
					env.domainHas(false, false, true),
				),
			},
		},
	})
}

// Name servers can't be read back, so the state keeps what was set. Njalla's
// own are used as "custom" ones, which is safe on the real test domain.
func TestDomainSettings_Nameservers(t *testing.T) {
	env := newTestEnv(t)
	env.resetDomain(t)
	cfg := func(ns string) string {
		return fmt.Sprintf(`
resource "njalla_domain_settings" "test" {
  domain      = %q
  nameservers = %s
}
`, env.Domain, ns)
	}
	sentNS := func(want ...string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			if env.fake == nil {
				return nil // the real API can't be asked
			}
			got := env.fake.Nameservers(env.Domain)
			if fmt.Sprint(got) != fmt.Sprint(want) && !(len(got) == 0 && len(want) == 0) {
				return fmt.Errorf("name servers at Njalla = %v, want %v", got, want)
			}
			return nil
		}
	}
	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: cfg(fmt.Sprintf("[%q, %q, %q]", njallaNameservers[0], njallaNameservers[1], njallaNameservers[2])),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("njalla_domain_settings.test", "nameservers.#", "3"),
					resource.TestCheckTypeSetElemAttr("njalla_domain_settings.test", "nameservers.*", njallaNameservers[0]),
					sentNS(njallaNameservers...),
				),
			},
			{
				// Case and a trailing dot don't count as a change.
				Config:   cfg(fmt.Sprintf("[%q, %q, %q]", strings.ToUpper(njallaNameservers[0])+".", njallaNameservers[1]+".", njallaNameservers[2])),
				PlanOnly: true,
			},
			{
				// Nor does their order, which would send a slow change to the registry.
				Config:   cfg(fmt.Sprintf("[%q, %q, %q]", njallaNameservers[2], njallaNameservers[0], njallaNameservers[1])),
				PlanOnly: true,
			},
			{
				Config: cfg("[]"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("njalla_domain_settings.test", "nameservers.#", "0"),
					sentNS(),
				),
			},
		},
	})
}

// With only the domain set, nothing is sent to edit-domain.
func TestDomainSettings_NothingSet(t *testing.T) {
	env := newTestEnv(t)
	if env.fake == nil {
		t.Skip("counts calls on the fake")
	}
	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
resource "njalla_domain_settings" "test" {
  domain = %q
}
`, env.Domain),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("njalla_domain_settings.test", "locked", "true"),
				func(*terraform.State) error {
					if n := env.fake.Calls()["edit-domain"]; n != 0 {
						return fmt.Errorf("edit-domain called %d times", n)
					}
					return nil
				},
			),
		}},
	})
}
