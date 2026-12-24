package provider

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// The lists change when Njalla adds or retires a type or image, so against
// the real API the test only checks they're there and look like names.
func TestServerCatalog(t *testing.T) {
	env := newTestEnv(t)
	name := regexp.MustCompile(`^[a-z0-9]+$`)
	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{{
			Config: `
data "njalla_server_types" "all" {}
data "njalla_server_images" "all" {}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.njalla_server_types.all", "id", "server_types"),
				resource.TestMatchResourceAttr("data.njalla_server_types.all", "types.#", regexp.MustCompile(`^[1-9]`)),
				resource.TestMatchResourceAttr("data.njalla_server_types.all", "types.0", name),
				resource.TestCheckResourceAttr("data.njalla_server_images.all", "id", "server_images"),
				resource.TestMatchResourceAttr("data.njalla_server_images.all", "images.#", regexp.MustCompile(`^[1-9]`)),
				resource.TestMatchResourceAttr("data.njalla_server_images.all", "images.0", name),
				resource.TestCheckTypeSetElemAttr("data.njalla_server_images.all", "images.*", "empty"),
			),
		}},
	})
}

// On the fake, the lists are exactly what Njalla listed.
func TestServerCatalog_Fake(t *testing.T) {
	env := newTestEnv(t)
	if env.Live {
		t.Skip("checks the fake's exact lists")
	}
	env.run(t, resource.TestCase{
		Steps: []resource.TestStep{{
			Config: `data "njalla_server_types" "all" {}`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.njalla_server_types.all", "types.#", "6"),
				resource.TestCheckResourceAttr("data.njalla_server_types.all", "types.0", "njalla1"),
				resource.TestCheckResourceAttr("data.njalla_server_types.all", "types.5", "njalla6"),
			),
		}},
	})
}
