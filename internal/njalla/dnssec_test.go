package njalla_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
	"github.com/free-kittens/terraform-provider-njalla/internal/njalla/njallatest"
)

func TestDNSSEC_OnFake(t *testing.T) {
	ctx := context.Background()
	srv := njallatest.NewServer(t, "secret", "a.test")
	c := srv.Client()
	ds := njalla.DNSSECRecord{Algorithm: 13, DigestType: 2, KeyTag: 12345, Digest: strings.Repeat("ab", 32)}

	// Njalla's own name servers: refused.
	if _, err := c.AddDNSSEC(ctx, "a.test", ds); !njalla.IsPermissionDenied(err) {
		t.Fatalf("err = %v, want Permission denied", err)
	}

	ns := []string{"ns1.example.org", "ns2.example.org"}
	if _, err := c.EditDomain(ctx, "a.test", njalla.DomainChanges{Nameservers: &ns}); err != nil {
		t.Fatal(err)
	}
	first, err := c.AddDNSSEC(ctx, "a.test", ds)
	if err != nil {
		t.Fatal(err)
	}
	// The same record again gets its own id.
	second, err := c.AddDNSSEC(ctx, "a.test", ds)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == "" || first.ID == second.ID {
		t.Fatalf("ids %q and %q", first.ID, second.ID)
	}
	if d, _ := c.GetDomain(ctx, "a.test"); !*d.DNSSECEnabled {
		t.Error("dnssec_enabled should follow the records")
	}

	// A record Njalla drops is an error, not a success with no id.
	bad := ds
	bad.Digest = "abcd"
	if _, err := c.AddDNSSEC(ctx, "a.test", bad); !errors.Is(err, njalla.ErrDNSSECNotStored) {
		t.Fatalf("err = %v, want ErrDNSSECNotStored", err)
	}

	if err := c.RemoveDNSSEC(ctx, "a.test", first.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := c.ListDNSSEC(ctx, "a.test"); len(list) != 1 || list[0].ID != second.ID {
		t.Fatalf("after remove: %+v", list)
	}

	// Back to Njalla's name servers deletes the records.
	empty := []string{}
	if _, err := c.EditDomain(ctx, "a.test", njalla.DomainChanges{Nameservers: &empty}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.EditDomain(ctx, "a.test", njalla.DomainChanges{Nameservers: &ns}); err != nil {
		t.Fatal(err)
	}
	if list, _ := c.ListDNSSEC(ctx, "a.test"); len(list) != 0 {
		t.Fatalf("records survived the switch: %+v", list)
	}
}
