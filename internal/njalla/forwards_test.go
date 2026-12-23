package njalla_test

import (
	"context"
	"testing"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
	"github.com/free-kittens/terraform-provider-njalla/internal/njalla/njallatest"
)

func TestForwards_OnFake(t *testing.T) {
	ctx := context.Background()
	srv := njallatest.NewServer(t, "secret", "a.test")
	c := srv.Client()

	if _, err := c.AddForward(ctx, "a.test", "info", "me@example.com"); !njalla.IsPermissionDenied(err) {
		t.Fatalf("forwarding off: err = %v, want Permission denied", err)
	}
	on, off := true, false
	if _, err := c.EditDomain(ctx, "a.test", njalla.DomainChanges{MailForwarding: &on}); err != nil {
		t.Fatal(err)
	}

	f, err := c.AddForward(ctx, "a.test", "info", "me@example.com")
	if err != nil || f.From != "info@a.test" || f.LocalPart() != "info" {
		t.Fatalf("add = %+v, %v", f, err)
	}
	// One forward per from: adding again replaces the target.
	if _, err := c.AddForward(ctx, "a.test", "info", "you@example.com"); err != nil {
		t.Fatal(err)
	}
	if list, _ := c.ListForwards(ctx, "a.test"); len(list) != 1 || list[0].To != "you@example.com" {
		t.Fatalf("after replacing: %+v", list)
	}

	// Only an exact match is removed, silently either way.
	if err := c.RemoveForward(ctx, "a.test", "info", "me@example.com"); err != nil {
		t.Fatal(err)
	}
	if g, _ := c.GetForward(ctx, "a.test", "info"); g == nil {
		t.Fatal("removed with the wrong target")
	}
	if err := c.RemoveForward(ctx, "a.test", "info", "you@example.com"); err != nil {
		t.Fatal(err)
	}
	if g, _ := c.GetForward(ctx, "a.test", "info"); g != nil {
		t.Fatalf("still there: %+v", g)
	}

	// Turning forwarding off deletes the forwards.
	if _, err := c.AddForward(ctx, "a.test", "*", "me@example.com"); err != nil {
		t.Fatal(err)
	}
	for _, v := range []*bool{&off, &on} {
		if _, err := c.EditDomain(ctx, "a.test", njalla.DomainChanges{MailForwarding: v}); err != nil {
			t.Fatal(err)
		}
	}
	if list, _ := c.ListForwards(ctx, "a.test"); len(list) != 0 {
		t.Fatalf("survived forwarding off: %+v", list)
	}
}
