package njalla_test

import (
	"context"
	"testing"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla/njallatest"
)

func TestGetTLDs_OnFake(t *testing.T) {
	c := njallatest.NewServer(t, "secret", "a.test").Client()
	tlds, err := c.GetTLDs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(tlds) != len(njallatest.TLDs) {
		t.Fatalf("got %d TLDs, want %d", len(tlds), len(njallatest.TLDs))
	}
	fyi, ok := tlds["fyi"]
	if !ok || fyi.Price != 15 || fyi.MaxYears != 10 || !fyi.DNSSEC || fyi.MinYears != nil {
		t.Errorf("fyi = %+v, %v (keys lose the leading dot)", fyi, ok)
	}
	if ai := tlds["ai"]; ai.MinYears == nil || *ai.MinYears != 2 {
		t.Errorf("ai min_years = %v, want 2", ai.MinYears)
	}
	if tlds["news"].DNSSEC {
		t.Error("news: dnssec = true, want false")
	}
}
