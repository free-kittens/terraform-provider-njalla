package provider

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

// envTokensToken holds a token that may only call the four token methods.
// Against the real API, the token tests run only when it is set, with that
// token instead of NJALLA_API_TOKEN: a token that can call list-tokens can
// read every token in the account. CI never sets it.
const envTokensToken = "NJALLA_TEST_API_TOKENS"

// Every token the tests make is limited to 192.0.2.1, an address for
// documentation, so it can't be used even if it leaked.
const testTokenFrom = `["192.0.2.1"]`

func tokenEnv(t *testing.T) *testEnv {
	env := newTestEnv(t)
	if env.Live {
		key := os.Getenv(envTokensToken)
		if key == "" {
			t.Skip("needs " + envTokensToken + ", a token that may only call the token methods")
		}
		t.Setenv(envToken, key)
		env.client = liveClient(key)
	}
	return env
}

// tokenAt checks the token at Njalla, found by the key in the state.
func (e *testEnv) tokenAt(check func(*njalla.Token) error) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		key := s.RootModule().Resources["njalla_api_token.test"].Primary.Attributes["key"]
		tok, err := e.client.GetToken(context.Background(), key)
		if err != nil {
			return err
		}
		if tok == nil {
			return fmt.Errorf("the token isn't at Njalla")
		}
		return check(tok)
	}
}

// noTokens checks no token with a comment starting with prefix is left.
func (e *testEnv) noTokens(prefix string) func(*terraform.State) error {
	return func(*terraform.State) error {
		list, err := e.client.ListTokens(context.Background())
		if err != nil {
			return err
		}
		for _, tok := range list {
			if strings.HasPrefix(tok.Comment, prefix) {
				return fmt.Errorf("token %q still exists", tok.Comment)
			}
		}
		return nil
	}
}

func tokenConfig(comment, body string) string {
	return fmt.Sprintf(`
resource "njalla_api_token" "test" {
  name        = %q
  allowed_ips = %s
  %s
}
`, comment, testTokenFrom, body)
}

func TestAPIToken_Lifecycle(t *testing.T) {
	env := tokenEnv(t)
	comment := acctest.RandomWithPrefix("tfacc")
	env.run(t, resource.TestCase{
		CheckDestroy: env.noTokens(comment),
		Steps: []resource.TestStep{
			{
				// An ACME token: TXT records under _acme-challenge on one domain.
				Config: tokenConfig(comment, fmt.Sprintf(`
  allowed_domains  = [%q]
  allowed_methods  = ["add-record", "remove-record", "list-records"]
  allowed_prefixes = ["_acme-challenge"]
  allowed_types    = ["TXT"]`, env.Domain)),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestMatchResourceAttr("njalla_api_token.test", "id", regexp.MustCompile(`^sha256:[0-9a-f]{16}$`)),
					resource.TestMatchResourceAttr("njalla_api_token.test", "key", regexp.MustCompile(`^\S{40}$`)),
					resource.TestCheckResourceAttrSet("njalla_api_token.test", "created"),
					env.tokenAt(func(tok *njalla.Token) error {
						if !slices.Equal(tok.Domains, []string{env.Domain}) || !slices.Equal(tok.From, []string{"192.0.2.1"}) ||
							len(tok.Methods) != 3 || !slices.Equal(tok.Types, []string{"TXT"}) {
							return fmt.Errorf("stored domains %v, from %v, %d methods, types %v", tok.Domains, tok.From, len(tok.Methods), tok.Types)
						}
						return nil
					}),
				),
			},
			{
				// Removing limits and renaming edit the token in place.
				Config: tokenConfig(comment+"-b", `allowed_methods = ["get-tlds"]`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("njalla_api_token.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: env.tokenAt(func(tok *njalla.Token) error {
					if tok.Comment != comment+"-b" || tok.Domains != nil || tok.Prefixes != nil || tok.Types != nil ||
						!slices.Equal(tok.Methods, []string{"get-tlds"}) {
						return fmt.Errorf("after the edit: comment %q, domains %v, prefixes %v, types %v, methods %v",
							tok.Comment, tok.Domains, tok.Prefixes, tok.Types, tok.Methods)
					}
					return nil
				}),
			},
			{
				ResourceName:      "njalla_api_token.test",
				ImportState:       true,
				ImportStateId:     comment + "-b",
				ImportStateVerify: true,
			},
		},
	})
}

// Njalla drops a domain that isn't in the account and makes the token
// anyway, with no domain limit. The provider removes that token and fails.
func TestAPIToken_DroppedOnCreate(t *testing.T) {
	env := tokenEnv(t)
	comment := acctest.RandomWithPrefix("tfacc")
	env.run(t, resource.TestCase{
		CheckDestroy: env.noTokens(comment),
		Steps: []resource.TestStep{{
			Config: tokenConfig(comment, `
  allowed_domains = ["tfacc-not-mine.example"]
  allowed_methods = ["get-domain"]`),
			ExpectError: regexp.MustCompile(`(?s)Njalla didn't store\s+allowed_domains\s+"tfacc-not-mine.example".*token\s+was\s+removed`),
		}},
	})
	if err := env.noTokens(comment)(nil); err != nil {
		t.Error(err)
	}
}

// An edit that Njalla stores only partly is undone.
func TestAPIToken_DroppedOnUpdate(t *testing.T) {
	env := tokenEnv(t)
	comment := acctest.RandomWithPrefix("tfacc")
	env.run(t, resource.TestCase{
		CheckDestroy: env.noTokens(comment),
		Steps: []resource.TestStep{
			{Config: tokenConfig(comment, fmt.Sprintf(`
  allowed_domains = [%q]
  allowed_methods = ["get-domain"]`, env.Domain))},
			{
				Config: tokenConfig(comment, `
  allowed_domains = ["tfacc-not-mine.example"]
  allowed_methods = ["get-domain"]`),
				ExpectError: regexp.MustCompile(`(?s)limits\s+were\s+put\s+back`),
			},
			{
				// The token still has its old domain limit.
				Config: tokenConfig(comment, fmt.Sprintf(`
  allowed_domains = [%q]
  allowed_methods = ["get-domain"]`, env.Domain)),
				PlanOnly: true,
			},
		},
	})
}

func TestAPIToken_Validation(t *testing.T) {
	env := newTestEnv(t)
	for name, c := range map[string]struct{ body, err string }{
		"empty set":         {`allowed_methods = []`, `at least 1`},
		"unknown method":    {`allowed_methods = ["get-everything"]`, `value must be one of`},
		"upper-case domain": {`allowed_methods = ["get-tlds"]` + "\n" + `allowed_domains = ["Example.COM"]`, `lower-case domain`},
	} {
		t.Run(name, func(t *testing.T) {
			env.run(t, resource.TestCase{
				CheckDestroy: func(*terraform.State) error { return nil },
				Steps: []resource.TestStep{{
					Config:      tokenConfig("tfacc-v", c.body),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(c.err),
				}},
			})
		})
	}
	t.Run("allowed_ips not an address", func(t *testing.T) {
		env.run(t, resource.TestCase{
			CheckDestroy: func(*terraform.State) error { return nil },
			Steps: []resource.TestStep{{
				Config: `
resource "njalla_api_token" "test" {
  name            = "tfacc-v"
  allowed_ips     = ["my laptop"]
  allowed_methods = ["get-tlds"]
}`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Invalid address`),
			}},
		})
	})
}
