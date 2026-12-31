package provider

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
	"github.com/free-kittens/terraform-provider-njalla/internal/njalla/njallatest"
)

func TestMain(m *testing.M) {
	resource.TestMain(m)
}

// The sweeper removes records that a failed real-API test run left behind on
// the test domain. It only ever touches records the tests create: names
// starting with "tfacc-" or "_tfacc-", or a TXT record at "@" whose content
// starts with "tfacc-", glue records and email forwards named "tfacc-...", and,
// with NJALLA_TEST_SERVERS=1, servers named "tfacc-...". Run it with
// `make sweep`.
func init() {
	resource.AddTestSweepers("njalla_record", &resource.Sweeper{
		Name: "njalla_record",
		F:    sweepRecords,
	})
	resource.AddTestSweepers("njalla_api_token", &resource.Sweeper{
		Name: "njalla_api_token",
		F:    sweepTokens,
	})
	resource.AddTestSweepers("njalla_vpn", &resource.Sweeper{
		Name: "njalla_vpn",
		F:    sweepVPNs,
	})
	resource.AddTestSweepers("njalla_glue_record", &resource.Sweeper{
		Name: "njalla_glue_record",
		F:    sweepGlue,
	})
	resource.AddTestSweepers("njalla_email_forward", &resource.Sweeper{
		Name: "njalla_email_forward",
		F:    sweepForwards,
	})
	resource.AddTestSweepers("njalla_server", &resource.Sweeper{
		Name: "njalla_server",
		F:    sweepServers,
	})
}

// sweepServers removes servers the tests made: names starting with tfacc-.
// Like the server tests, it only runs with NJALLA_TEST_SERVERS=1, and the
// token needs list-servers and remove-server.
func sweepServers(_ string) error {
	if os.Getenv(envTestServers) != "1" {
		return nil
	}
	token := os.Getenv(envToken)
	if token == "" {
		return fmt.Errorf("sweeping needs %s", envToken)
	}
	ctx := context.Background()
	c := liveClient(token)
	list, err := c.ListServers(ctx)
	if err != nil {
		return err
	}
	for _, s := range list {
		if !strings.HasPrefix(s.Name, "tfacc-") {
			continue
		}
		if _, err := c.RemoveServer(ctx, s.ID); err != nil {
			return fmt.Errorf("removing server %s: %w", s.ID, err)
		}
		fmt.Printf("removed server %s (%s)\n", s.Name, s.ID)
	}
	return nil
}

// sweepGlue removes glue records the tests made: names starting with tfacc-.
func sweepGlue(_ string) error {
	token, domain := os.Getenv(envToken), os.Getenv("NJALLA_TEST_DOMAIN")
	if token == "" || domain == "" {
		return fmt.Errorf("sweeping needs %s and NJALLA_TEST_DOMAIN", envToken)
	}
	ctx := context.Background()
	c := liveClient(token)
	list, err := c.ListGlue(ctx, domain)
	if err != nil {
		return err
	}
	for _, g := range list {
		if !strings.HasPrefix(g.Name, "tfacc-") {
			continue
		}
		if err := c.RemoveGlue(ctx, domain, g.Name); err != nil {
			return fmt.Errorf("removing glue %s: %w", g.Name, err)
		}
		fmt.Printf("removed glue %s\n", g.Name)
	}
	return nil
}

// sweepForwards removes email forwards the tests made: local parts starting
// with tfacc-. With mail forwarding off, Njalla refuses to list forwards, and
// there are none to remove.
func sweepForwards(_ string) error {
	token, domain := os.Getenv(envToken), os.Getenv("NJALLA_TEST_DOMAIN")
	if token == "" || domain == "" {
		return fmt.Errorf("sweeping needs %s and NJALLA_TEST_DOMAIN", envToken)
	}
	ctx := context.Background()
	c := liveClient(token)
	list, err := c.ListForwards(ctx, domain)
	if njalla.IsPermissionDenied(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, f := range list {
		if !strings.HasPrefix(f.LocalPart(), "tfacc-") {
			continue
		}
		// Njalla only removes an exact match of from and to.
		if err := c.RemoveForward(ctx, domain, f.LocalPart(), f.To); err != nil {
			return fmt.Errorf("removing forward %s: %w", f.From, err)
		}
		fmt.Printf("removed forward %s\n", f.LocalPart())
	}
	return nil
}

func TestSweepForwards(t *testing.T) {
	const domain = "example.com"
	fake := njallatest.NewServer(t, "test-token", domain)
	t.Setenv(envToken, fake.Token)
	t.Setenv(envEndpoint, fake.URL)
	t.Setenv("NJALLA_TEST_DOMAIN", domain)
	ctx := context.Background()
	c := liveClient(fake.Token)

	// Mail forwarding off: nothing to list, nothing to remove.
	if err := sweepForwards(""); err != nil {
		t.Fatalf("sweeping with forwarding off: %v", err)
	}

	on := true
	if _, err := c.EditDomain(ctx, domain, njalla.DomainChanges{MailForwarding: &on}); err != nil {
		t.Fatal(err)
	}
	for local, to := range map[string]string{
		"tfacc-123":   "tfacc-1@example.org",
		"tfacc-456":   "someone@example.org",
		"info":        "tfacc-2@example.org",
		"mytfacc-789": "someone@example.org",
	} {
		if _, err := c.AddForward(ctx, domain, local, to); err != nil {
			t.Fatal(err)
		}
	}
	if err := sweepForwards(""); err != nil {
		t.Fatal(err)
	}
	list, err := c.ListForwards(ctx, domain)
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, f := range list {
		left = append(left, f.LocalPart())
	}
	slices.Sort(left)
	if want := []string{"info", "mytfacc-789"}; !slices.Equal(left, want) {
		t.Fatalf("forwards left: %v, want %v", left, want)
	}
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
	c := liveClient(token)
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

// sweepVPNs removes VPNs the tests left behind: only names starting with
// "tfacc-", and only with NJALLA_TEST_VPN=1, since only those runs buy VPNs.
// Every other VPN in the account is left alone.
func sweepVPNs(_ string) error {
	if os.Getenv("NJALLA_TEST_VPN") != "1" {
		return nil
	}
	token := os.Getenv(envToken)
	if token == "" {
		return fmt.Errorf("sweeping needs %s", envToken)
	}
	ctx := context.Background()
	c := liveClient(token)
	list, err := c.ListVPNs(ctx)
	if err != nil {
		return err
	}
	for _, v := range list {
		if !strings.HasPrefix(v.Name, "tfacc-") {
			continue
		}
		if err := c.RemoveVPN(ctx, v.ID); err != nil {
			return fmt.Errorf("removing VPN %s: %w", v.Name, err)
		}
		fmt.Printf("removed VPN %s\n", v.Name)
	}
	return nil
}

// sweepTokens removes API tokens the tests left behind: only those whose
// comment starts with "tfacc-", using the token in NJALLA_TEST_API_TOKENS.
// It never prints a key.
func sweepTokens(_ string) error {
	key := os.Getenv(envTokensToken)
	if key == "" {
		return nil
	}
	ctx := context.Background()
	c := liveClient(key)
	list, err := c.ListTokens(ctx)
	if err != nil {
		return err
	}
	for _, t := range list {
		if !strings.HasPrefix(t.Comment, "tfacc-") {
			continue
		}
		if err := c.RemoveToken(ctx, t.Key); err != nil && !njalla.IsNoSuchToken(err) {
			return fmt.Errorf("removing token %s: %w", t.Comment, err)
		}
		fmt.Printf("removed token %s\n", t.Comment)
	}
	return nil
}
