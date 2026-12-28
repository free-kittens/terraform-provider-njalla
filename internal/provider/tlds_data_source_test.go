package provider

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Njalla's prices and list change, so against the real API the test only
// checks the test domain's TLD is there and looks right.
func TestTLDsDataSource(t *testing.T) {
	env := newTestEnv(t)
	tld := "fyi" // the fake's test domain is under .test, which isn't for sale
	if env.Live {
		tld = regexp.MustCompile(`[^.]+$`).FindString(env.Domain)
	}
	key := "data.njalla_tlds.all"
	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{{
			Config: `data "njalla_tlds" "all" {}`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(key, "id", "tlds"),
				resource.TestMatchResourceAttr(key, "tlds.%", regexp.MustCompile(`^[1-9]`)),
				resource.TestMatchResourceAttr(key, "tlds."+tld+".price", regexp.MustCompile(`^[0-9.]+$`)),
				resource.TestMatchResourceAttr(key, "tlds."+tld+".max_years", regexp.MustCompile(`^[1-9][0-9]*$`)),
				resource.TestCheckResourceAttrSet(key, "tlds."+tld+".dnssec"),
				resource.TestCheckNoResourceAttr(key, "tlds."+tld+".min_years"),
				// Keys have no leading dot.
				resource.TestCheckNoResourceAttr(key, "tlds..fyi.price"),
			),
		}},
	})
}

// On the fake, the values are what Njalla returned.
func TestTLDsDataSource_Fake(t *testing.T) {
	env := newTestEnv(t)
	if env.Live {
		t.Skip("checks the fake's exact values")
	}
	key := "data.njalla_tlds.all"
	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{{
			Config: `data "njalla_tlds" "all" {}`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(key, "tlds.%", "5"),
				resource.TestCheckResourceAttr(key, "tlds.fyi.price", "15"),
				resource.TestCheckResourceAttr(key, "tlds.ai.min_years", "2"),
				resource.TestCheckResourceAttr(key, "tlds.news.dnssec", "false"),
				resource.TestCheckResourceAttr(key, "tlds.fi.max_years", "5"),
			),
		}},
	})
}
