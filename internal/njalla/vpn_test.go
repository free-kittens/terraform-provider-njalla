package njalla_test

import (
	"context"
	"strings"
	"testing"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
	"github.com/free-kittens/terraform-provider-njalla/internal/njalla/njallatest"
)

func TestVPN_OnFake(t *testing.T) {
	ctx := context.Background()
	c := njallatest.NewServer(t, "secret", "a.test").Client()
	id, err := c.AddVPN(ctx, "tfacc-1", false)
	if err != nil || len(id) != 32 {
		t.Fatalf("add = %q, %v", id, err)
	}
	v, err := c.GetVPN(ctx, id)
	if err != nil || v.Name != "tfacc-1" || v.Autorenew || !strings.Contains(v.WireGuard, "PrivateKey = ") {
		t.Fatalf("get = %+v, %v", v, err)
	}
	name, key := "tfacc-2", "xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg="
	if err := c.EditVPN(ctx, id, njalla.VPNChanges{Name: &name, PublicKey: &key}); err != nil {
		t.Fatal(err)
	}
	if v, _ = c.GetVPN(ctx, id); v.Name != "tfacc-2" || !strings.Contains(v.WireGuard, "PrivateKey = <your private key here>") {
		t.Fatalf("after edit: name %q, config without the placeholder", v.Name)
	}
	list, err := c.ListVPNs(ctx)
	if err != nil || len(list) != 1 || list[0].WireGuard != "" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if err := c.RemoveVPN(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetVPN(ctx, id); !njalla.IsNotFound(err) {
		t.Fatalf("after remove: err = %v, want not found", err)
	}
}
