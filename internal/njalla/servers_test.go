package njalla_test

import (
	"context"
	"slices"
	"testing"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla/njallatest"
)

func TestServerCatalog_OnFake(t *testing.T) {
	ctx := context.Background()
	c := njallatest.NewServer(t, "secret", "a.test").Client()
	types, err := c.ListServerTypes(ctx)
	if err != nil || !slices.Equal(types, njallatest.ServerTypes) {
		t.Fatalf("types = %v, %v", types, err)
	}
	images, err := c.ListServerImages(ctx)
	if err != nil || !slices.Equal(images, njallatest.ServerImages) {
		t.Fatalf("images = %v, %v", images, err)
	}
}
