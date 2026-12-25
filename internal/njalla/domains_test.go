package njalla_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
	"github.com/free-kittens/terraform-provider-njalla/internal/njalla/njallatest"
)

// The shape get-domain had for a .nu domain on 2026-12-22: no locked, and
// whois contacts, which the client must not keep.
const nuDomain = `{"jsonrpc":"2.0","id":"1","result":{
  "name":"example.nu","status":"active","expiry":"2027-06-01T10:00:00Z",
  "autorenew":true,"mailforwarding":false,"dnssec_enabled":true,"dnssec_type":"dsData",
  "max_nameservers":10,"max_static_pages":3,"contacts":{"owner":"c-123"}}}`

func TestGetDomain_MissingFields(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string            `json:"method"`
			Params map[string]string `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Method != "get-domain" || req.Params["domain"] != "example.nu" {
			t.Errorf("got %s %v", req.Method, req.Params)
		}
		_, _ = w.Write([]byte(nuDomain))
	}))
	defer srv.Close()

	d, err := njalla.New("t", njalla.WithEndpoint(srv.URL)).GetDomain(context.Background(), "example.nu")
	if err != nil {
		t.Fatal(err)
	}
	if d.Locked != nil {
		t.Errorf("locked = %v, want nil when Njalla leaves it out", *d.Locked)
	}
	if d.Autorenew == nil || !*d.Autorenew || d.DNSSECEnabled == nil || !*d.DNSSECEnabled {
		t.Errorf("autorenew/dnssec_enabled not decoded: %+v", d)
	}
	if d.MaxNameservers == nil || *d.MaxNameservers != 10 {
		t.Errorf("max_nameservers = %v", d.MaxNameservers)
	}
	b, _ := json.Marshal(d)
	if strings.Contains(string(b), "c-123") || strings.Contains(string(b), "contacts") {
		t.Errorf("contacts kept: %s", b)
	}
}

func TestDomainsOnFake(t *testing.T) {
	ctx := context.Background()
	srv := njallatest.NewServer(t, "secret", "b.test", "a.test")
	c := srv.Client()

	list, err := c.ListDomains(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Name != "a.test" || list[1].Name != "b.test" || list[0].Status != "active" {
		t.Fatalf("list-domains = %+v", list)
	}

	d, err := c.GetDomain(ctx, "a.test")
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "a.test" || d.Locked == nil || !*d.Locked || d.DNSSECType != "dsData" {
		t.Fatalf("get-domain = %+v", d)
	}

	if _, err := c.GetDomain(ctx, "not-mine.test"); err == nil || !strings.Contains(err.Error(), "Permission denied") {
		t.Fatalf("err = %v, want Permission denied", err)
	}
}

func TestEditDomain_SendsOnlySetFields(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Params map[string]any `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		got = req.Params
		_, _ = w.Write([]byte(nuDomain))
	}))
	defer srv.Close()
	c := njalla.New("t", njalla.WithEndpoint(srv.URL))

	f := false
	empty := []string{}
	if _, err := c.EditDomain(context.Background(), "example.nu", njalla.DomainChanges{Lock: &f, Nameservers: &empty}); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got)
	if string(b) != `{"domain":"example.nu","lock":false,"nameservers":[]}` {
		t.Fatalf("sent %s", b)
	}
}

func TestEditDomain_ForwardingReplacesMX(t *testing.T) {
	ctx := context.Background()
	srv := njallatest.NewServer(t, "secret", "a.test")
	c := srv.Client()
	prio := int64(20)
	srv.Seed(njalla.Record{Domain: "a.test", Type: "MX", Name: "@", Content: "mx.elsewhere.test", Prio: &prio})
	srv.Seed(njalla.Record{Domain: "a.test", Type: "TXT", Name: "@", Content: "keep me"})

	on, off := true, false
	d, err := c.EditDomain(ctx, "a.test", njalla.DomainChanges{MailForwarding: &on})
	if err != nil || d.MailForwarding == nil || !*d.MailForwarding {
		t.Fatalf("on: %+v %v", d, err)
	}
	var types []string
	for _, r := range srv.Records("a.test") {
		types = append(types, r.Type+" "+r.Name+" "+r.Content)
	}
	if strings.Join(types, ",") != "TXT @ keep me,A mail "+njallatest.ForwardingMailIP+",MX @ mail" {
		t.Fatalf("records with forwarding on: %v", types)
	}

	if _, err := c.EditDomain(ctx, "a.test", njalla.DomainChanges{MailForwarding: &off}); err != nil {
		t.Fatal(err)
	}
	if r := srv.Records("a.test"); len(r) != 1 || r[0].Type != "TXT" {
		t.Fatalf("records with forwarding off: %+v", r)
	}

	ns := []string{"ns1.example.org", "ns2.example.org"}
	if _, err := c.EditDomain(ctx, "a.test", njalla.DomainChanges{Nameservers: &ns}); err != nil {
		t.Fatal(err)
	}
	if got := srv.Nameservers("a.test"); strings.Join(got, ",") != "ns1.example.org,ns2.example.org" {
		t.Fatalf("nameservers = %v", got)
	}
}
