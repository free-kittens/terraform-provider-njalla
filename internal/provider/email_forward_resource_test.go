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

// The forwards go to example.com, which takes no mail, so nothing is ever
// delivered anywhere.

// forwardAt checks the forward at Njalla. An empty to means it must be gone.
func (e *testEnv) forwardAt(from, to string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		f, err := e.client.GetForward(context.Background(), e.Domain, from)
		if err != nil {
			return err
		}
		switch {
		case to == "" && f != nil:
			return fmt.Errorf("forward %s → %s still exists", f.From, f.To)
		case to == "":
			return nil
		case f == nil:
			return fmt.Errorf("no forward for %s at Njalla", from)
		case f.To != to:
			return fmt.Errorf("%s forwards to %s, want %s", f.From, f.To, to)
		}
		return nil
	}
}

func forwardConfig(domain, from, to string) string {
	return fmt.Sprintf(`
resource "njalla_domain_settings" "test" {
  domain          = %[1]q
  mail_forwarding = true
}

resource "njalla_email_forward" "test" {
  domain     = %[1]q
  from       = %[2]q
  to         = %[3]q
  depends_on = [njalla_domain_settings.test]
}
`, domain, from, to)
}

func TestEmailForward_Lifecycle(t *testing.T) {
	env := newTestEnv(t)
	env.resetDomain(t)
	from := acctest.RandomWithPrefix("tfacc")

	env.run(t, resource.TestCase{
		CheckDestroy: env.forwardAt(from, ""),
		Steps: []resource.TestStep{
			{
				Config: forwardConfig(env.Domain, from, "tfacc-1@example.com"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("njalla_email_forward.test", "id", env.Domain+"/"+from),
					env.forwardAt(from, "tfacc-1@example.com"),
				),
			},
			{
				// A new target edits the forward in place.
				Config: forwardConfig(env.Domain, from, "tfacc-2@example.com"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("njalla_email_forward.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: env.forwardAt(from, "tfacc-2@example.com"),
			},
			{
				ResourceName:      "njalla_email_forward.test",
				ImportState:       true,
				ImportStateId:     env.Domain + "/" + from + "@" + env.Domain, // a full address works too
				ImportStateVerify: true,
			},
		},
	})
}

func TestEmailForward_CatchAll(t *testing.T) {
	env := newTestEnv(t)
	env.resetDomain(t)
	env.run(t, resource.TestCase{
		CheckDestroy: env.forwardAt("*", ""),
		Steps: []resource.TestStep{{
			Config: forwardConfig(env.Domain, "*", "tfacc-all@example.com"),
			Check:  env.forwardAt("*", "tfacc-all@example.com"),
		}},
	})
}

// Without mail forwarding, Njalla refuses forwards, and the error says what
// to do. Nothing is created.
func TestEmailForward_ForwardingOff(t *testing.T) {
	env := newTestEnv(t)
	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
resource "njalla_email_forward" "test" {
  domain = %q
  from   = "tfacc-off"
  to     = "tfacc@example.com"
}
`, env.Domain),
			ExpectError: regexp.MustCompile(`mail_forwarding\s+=\s+true`),
		}},
	})
}

// Njalla would replace an existing forward, so creating one for an address
// that has one fails and leaves it alone.
func TestEmailForward_RefusesToOverwrite(t *testing.T) {
	env := newTestEnv(t)
	env.resetDomain(t)
	from := acctest.RandomWithPrefix("tfacc")
	on := true
	if err := env.editDomain(njalla.DomainChanges{MailForwarding: &on}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.client.AddForward(context.Background(), env.Domain, from, "tfacc-old@example.com"); err != nil {
		t.Fatal(err)
	}

	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{{
			Config:      forwardConfig(env.Domain, from, "tfacc-new@example.com"),
			ExpectError: regexp.MustCompile(`already\s+forwards\s+to\s+tfacc-old@example.com(?s:.*)import`),
		}},
	})
	if err := env.forwardAt(from, "tfacc-old@example.com")(nil); err != nil {
		t.Error(err)
	}
}

// Turning mail forwarding off deletes the forwards. The next plan creates
// the forward again instead of failing.
func TestEmailForward_GoneAfterForwardingOff(t *testing.T) {
	env := newTestEnv(t)
	env.resetDomain(t)
	from := acctest.RandomWithPrefix("tfacc")
	cfg := forwardConfig(env.Domain, from, "tfacc@example.com")
	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{
			{Config: cfg},
			{
				// Off, and left off: list-forwards is refused, and the
				// refresh must not fail on that.
				PreConfig: func() {
					off := false
					if err := env.editDomain(njalla.DomainChanges{MailForwarding: &off}); err != nil {
						t.Fatal(err)
					}
				},
				Config:             cfg,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				// On again: the forward is gone and is created again.
				PreConfig: func() {
					on := true
					if err := env.editDomain(njalla.DomainChanges{MailForwarding: &on}); err != nil {
						t.Fatal(err)
					}
				},
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("njalla_email_forward.test", plancheck.ResourceActionCreate),
					},
				},
				Check: env.forwardAt(from, "tfacc@example.com"),
			},
		},
	})
}

func TestEmailForward_Validation(t *testing.T) {
	env := newTestEnv(t)
	for name, c := range map[string]struct{ from, to, err string }{
		"from with domain": {"info@" + env.Domain, "me@example.com", `lower-case local part`},
		"from upper case":  {"Info", "me@example.com", `lower-case local part`},
		"to without @":     {"info", "me", `full email address`},
		"to two @":         {"info", "me@x@example.com", `full email address`},
	} {
		t.Run(name, func(t *testing.T) {
			env.run(t, resource.TestCase{
				Steps: []resource.TestStep{{
					Config:      forwardConfig(env.Domain, c.from, c.to),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(c.err),
				}},
			})
		})
	}
}
