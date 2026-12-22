package provider

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

func TestMain(m *testing.M) {
	resource.TestMain(m)
}

// The sweeper removes records that a failed real-API test run left behind on
// the test domain. It only ever touches records the tests create: names
// starting with "tfacc-" or "_tfacc-", or a TXT record at "@" whose content
// starts with "tfacc-". Run it with `make sweep`.
func init() {
	resource.AddTestSweepers("njalla_record", &resource.Sweeper{
		Name: "njalla_record",
		F:    sweepRecords,
	})
}

// isTestRecord reports whether a record was made by the tests.
func isTestRecord(r njalla.Record) bool {
	if strings.HasPrefix(r.Name, "tfacc-") || strings.HasPrefix(r.Name, "_tfacc-") {
		return true
	}
	return r.Name == "@" && r.Type == "TXT" && strings.HasPrefix(r.Content, "tfacc-")
}

func sweepRecords(_ string) error {
	token, domain := os.Getenv(envToken), os.Getenv("NJALLA_TEST_DOMAIN")
	if token == "" || domain == "" {
		return fmt.Errorf("sweeping needs %s and NJALLA_TEST_DOMAIN", envToken)
	}
	ctx := context.Background()
	c := njalla.New(token)
	records, err := c.ListRecords(ctx, domain)
	if err != nil {
		return err
	}
	for _, r := range records {
		if !isTestRecord(r) {
			continue
		}
		if err := c.RemoveRecord(ctx, domain, r.ID); err != nil {
			return fmt.Errorf("removing %s %s: %w", r.Type, r.Name, err)
		}
		fmt.Printf("removed %s %s (%s)\n", r.Type, r.Name, r.ID)
	}
	return nil
}

func TestIsTestRecord(t *testing.T) {
	for _, tt := range []struct {
		r    njalla.Record
		want bool
	}{
		{njalla.Record{Name: "tfacc-123", Type: "A"}, true},
		{njalla.Record{Name: "_tfacc-123._tcp", Type: "SRV"}, true},
		{njalla.Record{Name: "@", Type: "TXT", Content: "tfacc-123"}, true},
		{njalla.Record{Name: "@", Type: "TXT", Content: "v=spf1 -all"}, false},
		{njalla.Record{Name: "@", Type: "MX", Content: "tfacc-mail"}, false},
		{njalla.Record{Name: "www", Type: "CNAME", Content: "tfacc-x"}, false},
		{njalla.Record{Name: "mytfacc-1", Type: "A"}, false},
	} {
		if got := isTestRecord(tt.r); got != tt.want {
			t.Errorf("isTestRecord(%+v) = %v, want %v", tt.r, got, tt.want)
		}
	}
}
