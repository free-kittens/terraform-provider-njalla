package njalla_test

import (
	"context"
	"testing"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
	"github.com/free-kittens/terraform-provider-njalla/internal/njalla/njallatest"
)

func TestGlue_OnFake(t *testing.T) {
	ctx := context.Background()
	srv := njallatest.NewServer(t, "secret", "a.test")
	c := srv.Client()

	if err := c.AddGlue(ctx, "a.test", njalla.Glue{Name: "ns1", Address4: "192.0.2.53", Address6: "2001:db8::53"}); err != nil {
		t.Fatal(err)
	}
	g, err := c.GetGlue(ctx, "a.test", "ns1")
	if err != nil || g == nil || g.Address6 != "2001:db8::53" {
		t.Fatalf("get = %+v, %v", g, err)
	}

	// Edit replaces both addresses.
	if err := c.EditGlue(ctx, "a.test", njalla.Glue{Name: "ns1", Address6: "2001:db8::54"}); err != nil {
		t.Fatal(err)
	}
	if g, _ := c.GetGlue(ctx, "a.test", "ns1"); g.Address4 != "" || g.Address6 != "2001:db8::54" {
		t.Fatalf("after edit = %+v", g)
	}

	if err := c.AddGlue(ctx, "a.test", njalla.Glue{Name: "ns2"}); err == nil {
		t.Fatal("glue without an address was accepted")
	}
	if err := c.EditGlue(ctx, "a.test", njalla.Glue{Name: "nope", Address4: "192.0.2.1"}); !njalla.IsNotFound(err) {
		t.Fatalf("edit missing: %v", err)
	}
	if err := c.RemoveGlue(ctx, "a.test", "NS1"); !njalla.IsNotFound(err) {
		t.Fatalf("names should match exactly: %v", err)
	}
	if err := c.RemoveGlue(ctx, "a.test", "ns1"); err != nil {
		t.Fatal(err)
	}
	if g, _ := c.GetGlue(ctx, "a.test", "ns1"); g != nil {
		t.Fatalf("still there: %+v", g)
	}
}
