// Package njallatest is an in-memory fake of the Njalla API's DNS record
// methods, for tests that must not touch a real account.
//
// It copies how the real API behaved when tested against it on 2026-12-22:
// record ids are JSON strings, a record created without a TTL is stored
// with TTL 10800, an empty name is refused, a missing record is a 404 "not
// found", remove-record answers with the records it removed, edit-record can
// change a record's type and returns the id, and a CNAME can't share its name
// with any other record. Dynamic records get a key made by Njalla in content,
// an update_url with that key and an empty current_ips; content can't be set for them, and an existing record can't
// be turned into one. get-domain answers a domain outside the account with
// 403 "Permission denied.", and list-domains gives name, status, expiry and
// autorenew of each domain. edit-domain answers like get-domain, never
// returns name servers, and turning mail forwarding on replaces the MX
// records on @ and the A record on mail with Njalla's own two, which
// turning it off removes. The DNSSEC methods answer 403 "Permission
// denied." unless the domain has custom name servers that aren't Njalla's;
// add-dnssec returns nothing, drops a record it doesn't accept without an
// error, and DNSSEC counts as enabled while there is a record. Going back to
// Njalla's name servers deletes the records. Glue records are keyed by
// their name as sent: add-glue overwrites one with the same name, edit-glue
// replaces both addresses, and edit-glue and remove-glue answer 404 "not
// found" for a name they don't have. Email forwards need mail forwarding
// on (403 "Permission denied." otherwise), get the domain appended to from
// and to when they have none, are one per from (adding replaces), are only
// removed by an exact from and to without any error, and are deleted when
// mail forwarding is turned off. Servers are made up: Njalla doesn't document what get-server returns, and
// the shape here is the one Sighery/gonjalla reads (id, name, type, os,
// status, expiry, autorenew, ssh_key, ips, reverse_name, os_state).
// add-server, reset-server and remove-server answer with a task that
// check-task reports as {"status": "running"} and then {"status": "done"};
// a server gets its addresses when its task is done. A server that doesn't
// exist is a 404 "not found". Anything
// it gets wrong compared with the real API should be fixed here and covered
// by a live acceptance test.
package njallatest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

// DefaultTTL is the TTL a record created without one gets, Dynamic records
// included. The real API accepts any value.
const DefaultTTL = 10800

var validTypes = []string{"A", "AAAA", "ANAME", "CAA", "CNAME", "DS", "Dynamic", "HTTPS", "MX", "NAPTR", "NS", "PTR", "SRV", "SSHFP", "SVCB", "TLSA", "TXT"}

// Server is a fake Njalla API.
type Server struct {
	*httptest.Server
	Token string

	mu         sync.Mutex
	nextID     int
	domains    map[string][]njalla.Record
	info       map[string]njalla.Domain
	ns         map[string][]string
	ds         map[string][]njalla.DNSSECRecord
	glue       map[string][]njalla.Glue
	fwd        map[string][]njalla.Forward
	vpns       map[string]*fakeVPN
	tokens     map[string]*njalla.Token
	tokenOrder []string
	vpnOrder   []string
	calls      map[string]int
	servers    map[string]*fakeServer
	tasks      map[string]int // polls left before the task is done

	// TaskPolls is how many times check-task answers that a task is still
	// running before it is done. Servers get their addresses when their
	// installation task is done.
	TaskPolls int
}

// NewDomain is what get-domain returns for a domain the fake was started
// with: an active, locked domain with Njalla's defaults, as trailingdot.fyi
// looked when it was new.
func NewDomain(name string) njalla.Domain {
	f, t := false, true
	ten, three := int64(10), int64(3)
	return njalla.Domain{
		Name: name, Status: "active", Expiry: "2027-12-22T13:55:59Z",
		Autorenew: &f, Locked: &t, MailForwarding: &f, DNSSECEnabled: &f, DNSSECType: "dsData",
		MaxNameservers: &ten, MaxStaticPages: &three,
	}
}

// NewServer starts a fake API that accepts token and owns the given domains.
// It is closed when the test ends.
func NewServer(t testing.TB, token string, domains ...string) *Server {
	s := &Server{Token: token, nextID: 1000, domains: map[string][]njalla.Record{}, info: map[string]njalla.Domain{}, ns: map[string][]string{}, ds: map[string][]njalla.DNSSECRecord{}, glue: map[string][]njalla.Glue{}, fwd: map[string][]njalla.Forward{}, vpns: map[string]*fakeVPN{}, tokens: map[string]*njalla.Token{}, calls: map[string]int{}, servers: map[string]*fakeServer{}, tasks: map[string]int{}, TaskPolls: 1}
	for _, d := range domains {
		s.domains[d] = nil
		s.info[d] = NewDomain(d)
	}
	s.Server = httptest.NewServer(http.HandlerFunc(s.handle))
	t.Cleanup(s.Close)
	return s
}

// Client returns a client for this server.
func (s *Server) Client() *njalla.Client {
	return njalla.New(s.Token, njalla.WithEndpoint(s.URL))
}

// Seed stores a record as it is given, without any checks, and returns its id.
// Use it to create records the way the Njalla panel might have stored them.
func (s *Server) Seed(r njalla.Record) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	r.ID = strconv.Itoa(s.nextID)
	s.domains[r.Domain] = append(s.domains[r.Domain], r)
	return r.ID
}

// SetDomain replaces what get-domain and list-domains return for a domain,
// adding it to the account if it isn't there.
func (s *Server) SetDomain(d njalla.Domain) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.domains[d.Name]; !ok {
		s.domains[d.Name] = nil
	}
	s.info[d.Name] = d
}

// Nameservers returns the custom name servers last set with edit-domain, or
// nil for Njalla's own. The API itself never returns them.
func (s *Server) Nameservers(domain string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.ns[domain])
}

// The records Njalla adds when mail forwarding is turned on.
const (
	ForwardingMailIP = "95.215.19.18"
	ForwardingMX     = "mail"
)

// Calls returns how often each API method was called, for tests that check
// what a change sent to Njalla.
func (s *Server) Calls() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]int, len(s.calls))
	for k, v := range s.calls {
		out[k] = v
	}
	return out
}

// Servers returns copies of the servers in the account.
func (s *Server) Servers() []njalla.Server {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]njalla.Server, 0, len(s.servers))
	for _, f := range s.servers {
		out = append(out, s.serverView(f))
	}
	slices.SortFunc(out, func(a, b njalla.Server) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// Records returns a copy of a domain's records.
func (s *Server) Records(domain string) []njalla.Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.domains[domain])
}

type request struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	ID     any             `json:"id"`
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if r.Header.Get("Authorization") != "Njalla "+s.Token {
		writeError(w, req.ID, 403, "Permission denied")
		return
	}

	var p njalla.Record
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &p); err != nil {
			writeError(w, req.ID, 400, "invalid params: "+err.Error())
			return
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls[req.Method]++

	if strings.HasSuffix(req.Method, "-server") || req.Method == "list-servers" || req.Method == "check-task" {
		s.handleServer(w, req)
		return
	}

	switch req.Method {
	case "list-tokens", "add-token", "edit-token", "remove-token":
		s.handleToken(w, req.ID, req.Method, req.Params)
		return
	case "list-vpns", "get-vpn", "add-vpn", "edit-vpn", "remove-vpn":
		s.handleVPN(w, req.ID, req.Method, req.Params)
		return
	case "get-tlds":
		writeResult(w, req.ID, TLDs)
		return
	case "list-server-types":
		writeResult(w, req.ID, map[string]any{"types": ServerTypes})
		return
	case "list-server-images":
		writeResult(w, req.ID, map[string]any{"images": ServerImages})
		return
	case "list-domains":
		names := make([]string, 0, len(s.info))
		for n := range s.info {
			names = append(names, n)
		}
		slices.Sort(names)
		out := make([]map[string]any, 0, len(names))
		for _, n := range names {
			d := s.info[n]
			out = append(out, map[string]any{"name": d.Name, "status": d.Status, "expiry": d.Expiry, "autorenew": d.Autorenew})
		}
		writeResult(w, req.ID, map[string]any{"domains": out})
		return
	case "get-domain":
		d, ok := s.info[p.Domain]
		if !ok {
			writeError(w, req.ID, 403, "Permission denied.")
			return
		}
		writeResult(w, req.ID, d)
		return
	case "edit-domain":
		var ch struct {
			Domain string `json:"domain"`
			njalla.DomainChanges
		}
		if err := json.Unmarshal(req.Params, &ch); err != nil {
			writeError(w, req.ID, 400, "invalid params: "+err.Error())
			return
		}
		d, ok := s.info[ch.Domain]
		if !ok {
			writeError(w, req.ID, 403, "Permission denied.")
			return
		}
		if ch.MailForwarding != nil && (d.MailForwarding == nil || *d.MailForwarding != *ch.MailForwarding) {
			s.setForwarding(ch.Domain, *ch.MailForwarding)
		}
		if ch.MailForwarding != nil {
			d.MailForwarding = ptrTo(*ch.MailForwarding)
		}
		if ch.DNSSEC != nil {
			d.DNSSECEnabled = ptrTo(*ch.DNSSEC)
		}
		if ch.Lock != nil {
			d.Locked = ptrTo(*ch.Lock)
		}
		if ch.Nameservers != nil {
			s.ns[ch.Domain] = slices.Clone(*ch.Nameservers)
			if !s.customNS(ch.Domain) {
				delete(s.ds, ch.Domain)
				d.DNSSECEnabled = ptrTo(ch.DNSSEC != nil && *ch.DNSSEC)
			}
			if len(*ch.Nameservers) == 0 {
				delete(s.ns, ch.Domain)
			}
		}
		s.info[ch.Domain] = d
		writeResult(w, req.ID, d)
		return
	case "list-forwards", "add-forward", "remove-forward":
		var in struct {
			Domain string `json:"domain"`
			From   string `json:"from"`
			To     string `json:"to"`
		}
		if err := json.Unmarshal(req.Params, &in); err != nil {
			writeError(w, req.ID, 400, "invalid params: "+err.Error())
			return
		}
		d, ok := s.info[in.Domain]
		if !ok || d.MailForwarding == nil || !*d.MailForwarding {
			writeError(w, req.ID, 403, "Permission denied.")
			return
		}
		f := njalla.Forward{From: withDomain(in.From, in.Domain), To: withDomain(in.To, in.Domain)}
		list := s.fwd[in.Domain]
		switch req.Method {
		case "list-forwards":
			writeResult(w, req.ID, map[string]any{"forwards": append([]njalla.Forward{}, list...)})
		case "add-forward":
			list = slices.DeleteFunc(list, func(o njalla.Forward) bool { return o.From == f.From })
			s.fwd[in.Domain] = append(list, f)
			writeResult(w, req.ID, f)
		case "remove-forward":
			s.fwd[in.Domain] = slices.DeleteFunc(list, func(o njalla.Forward) bool { return o == f })
			writeResult(w, req.ID, map[string]any{})
		}
		return
	case "list-glue", "add-glue", "edit-glue", "remove-glue":
		// Two decodes: Glue has its own UnmarshalJSON, which would take
		// over an embedding struct and skip domain.
		var in struct {
			Domain string `json:"domain"`
			Glue   njalla.Glue
		}
		if err := json.Unmarshal(req.Params, &in.Glue); err != nil {
			writeError(w, req.ID, 400, "invalid params: "+err.Error())
			return
		}
		in.Domain = p.Domain
		if _, ok := s.info[in.Domain]; !ok {
			writeError(w, req.ID, 403, "Permission denied.")
			return
		}
		list := s.glue[in.Domain]
		i := slices.IndexFunc(list, func(g njalla.Glue) bool { return g.Name == in.Glue.Name })
		switch req.Method {
		case "list-glue":
			out := make([]map[string]any, 0, len(list))
			for _, g := range list {
				out = append(out, map[string]any{"name": g.Name, "address4": nullIfEmpty(g.Address4), "address6": nullIfEmpty(g.Address6)})
			}
			writeResult(w, req.ID, map[string]any{"glue": out})
			return
		case "remove-glue":
			if i < 0 {
				writeError(w, req.ID, 404, "not found")
				return
			}
			s.glue[in.Domain] = slices.Delete(list, i, i+1)
		default: // add-glue, edit-glue
			if msg := glueError(in.Glue); msg != "" {
				writeError(w, req.ID, 400, msg)
				return
			}
			switch {
			case i >= 0:
				list[i] = in.Glue
			case req.Method == "edit-glue":
				writeError(w, req.ID, 404, "not found")
				return
			default:
				s.glue[in.Domain] = append(list, in.Glue)
			}
		}
		writeResult(w, req.ID, map[string]any{})
		return
	case "list-dnssec", "add-dnssec", "remove-dnssec":
		var in struct {
			Domain string `json:"domain"`
			ID     string `json:"id"`
			njalla.DNSSECRecord
		}
		if err := json.Unmarshal(req.Params, &in); err != nil {
			writeError(w, req.ID, 400, "invalid params: "+err.Error())
			return
		}
		if _, ok := s.info[in.Domain]; !ok || !s.customNS(in.Domain) {
			writeError(w, req.ID, 403, "Permission denied.")
			return
		}
		switch req.Method {
		case "list-dnssec":
			writeResult(w, req.ID, map[string]any{"dnssec": append([]njalla.DNSSECRecord{}, s.ds[in.Domain]...)})
			return
		case "add-dnssec":
			if r := in.DNSSECRecord; r.PublicKey == "" && len(r.Digest) == digestLen[r.DigestType] && r.KeyTag != 0 {
				s.nextID++
				r.ID = fmt.Sprintf("FAKEDS%026d", s.nextID)
				s.ds[in.Domain] = append(s.ds[in.Domain], r)
			}
		case "remove-dnssec":
			s.ds[in.Domain] = slices.DeleteFunc(s.ds[in.Domain], func(r njalla.DNSSECRecord) bool { return r.ID == in.ID })
		}
		d := s.info[in.Domain]
		d.DNSSECEnabled = ptrTo(len(s.ds[in.Domain]) > 0)
		s.info[in.Domain] = d
		writeResult(w, req.ID, map[string]any{})
		return
	}

	records, ok := s.domains[p.Domain]
	if !ok {
		writeError(w, req.ID, 404, "Domain not found")
		return
	}

	switch req.Method {
	case "list-records":
		out := make([]map[string]any, 0, len(records))
		for _, rec := range records {
			out = append(out, toWire(rec))
		}
		writeResult(w, req.ID, map[string]any{"records": out})

	case "add-record":
		if !slices.Contains(validTypes, p.Type) || p.Name == "" || (p.Type == "Dynamic" && p.Content != "") {
			writeError(w, req.ID, 400, "Invalid DNS record")
			return
		}
		if msg := cnameConflict(records, p); msg != "" {
			writeError(w, req.ID, 400, msg)
			return
		}
		s.nextID++
		p.ID = strconv.Itoa(s.nextID)
		if p.Type == "Dynamic" {
			// Njalla makes the key; a fake one is fine as long as it is unique.
			p.Content = fmt.Sprintf("%016x", uint64(s.nextID)*0x9e3779b97f4a7c15)
			p.UpdateURL = updateURL(p)
		}
		if p.TTL == nil && p.Type != "HTTPS" && p.Type != "SVCB" {
			ttl := int64(DefaultTTL)
			p.TTL = &ttl
		}
		s.domains[p.Domain] = append(records, p)
		writeResult(w, req.ID, toWire(p))

	case "edit-record":
		i := indexOf(records, p.ID)
		if i < 0 {
			writeError(w, req.ID, 404, "not found")
			return
		}
		if msg := cnameConflict(records, p); msg != "" {
			writeError(w, req.ID, 400, msg)
			return
		}
		if p.Type == "Dynamic" {
			if records[i].Type != "Dynamic" || p.Content != "" {
				writeError(w, req.ID, 400, "Invalid DNS record")
				return
			}
			p.Content = records[i].Content
			p.UpdateURL = updateURL(p)
		}
		if p.TTL == nil {
			p.TTL = records[i].TTL
		}
		records[i] = p
		// The documentation says edit-record returns no id; it does.
		writeResult(w, req.ID, toWire(p))

	case "remove-record":
		i := indexOf(records, p.ID)
		if i < 0 {
			writeError(w, req.ID, 404, "not found")
			return
		}
		removed := toWire(records[i])
		s.domains[p.Domain] = slices.Delete(records, i, i+1)
		writeResult(w, req.ID, map[string]any{"records": []map[string]any{removed}})

	default:
		writeError(w, req.ID, 404, "Method not found")
	}
}

// setForwarding changes the records the way turning mail forwarding on or
// off did on the real API. Called with s.mu held.
func (s *Server) setForwarding(domain string, on bool) {
	records := slices.DeleteFunc(s.domains[domain], func(r njalla.Record) bool {
		if on {
			return (r.Type == "MX" && r.Name == "@") || (r.Type == "A" && r.Name == "mail")
		}
		return (r.Type == "MX" && r.Name == "@" && r.Content == ForwardingMX) ||
			(r.Type == "A" && r.Name == "mail" && r.Content == ForwardingMailIP)
	})
	if !on {
		delete(s.fwd, domain)
	}
	if on {
		ttl, prio := int64(DefaultTTL), int64(10)
		s.nextID++
		records = append(records, njalla.Record{ID: strconv.Itoa(s.nextID), Domain: domain, Type: "A", Name: "mail", Content: ForwardingMailIP, TTL: &ttl})
		s.nextID++
		records = append(records, njalla.Record{ID: strconv.Itoa(s.nextID), Domain: domain, Type: "MX", Name: "@", Content: ForwardingMX, TTL: &ttl, Prio: &prio})
	}
	s.domains[domain] = records
}

// digestLen is the hex length of a digest by digest type: SHA-1, SHA-256
// and SHA-384. The fake only knows dsData domains, like .fyi.
var digestLen = map[int64]int{1: 40, 2: 64, 4: 96}

// customNS reports whether the domain has custom name servers that aren't
// Njalla's own. Called with s.mu held.
func (s *Server) customNS(domain string) bool {
	for _, n := range s.ns[domain] {
		if !strings.Contains(n, ".njalla.") {
			return true
		}
	}
	return false
}

// glueError returns Njalla's message for addresses it refuses.
func glueError(g njalla.Glue) string {
	switch {
	case g.Address4 == "" && g.Address6 == "":
		return "IP address needed."
	case g.Address4 != "" && !isIP(g.Address4, true):
		return "Invalid IPv4."
	case g.Address6 != "" && !isIP(g.Address6, false):
		return "Invalid IPv6."
	}
	return ""
}

func isIP(s string, v4 bool) bool {
	a, err := netip.ParseAddr(s)
	return err == nil && a.Is4() == v4
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// withDomain appends @domain to an address without one, as Njalla does.
func withDomain(addr, domain string) string {
	if addr == "" || strings.Contains(addr, "@") {
		return addr
	}
	return addr + "@" + domain
}

// TLDs is a sample of what get-tlds returned on 2026-12-28, keyed with a
// leading dot as Njalla does. .ai was the one TLD with min_years.
var TLDs = map[string]map[string]any{
	".fyi":  {"price": 15, "max_years": 10, "dnssec": true},
	".com":  {"price": 15, "max_years": 10, "dnssec": true},
	".ai":   {"price": 75, "max_years": 10, "dnssec": true, "min_years": 2},
	".news": {"price": 45, "max_years": 10, "dnssec": false},
	".fi":   {"price": 30, "max_years": 5, "dnssec": true},
}

// ServerTypes and ServerImages are what Njalla listed on 2026-12-24.
var (
	ServerTypes  = []string{"njalla1", "njalla2", "njalla3", "njalla4", "njalla5", "njalla6"}
	ServerImages = []string{"debian13", "debian12", "ubuntu2604", "ubuntu2404", "rockylinux10", "alpine324", "archlinux", "empty"}
)

func ptrTo[T any](v T) *T { return &v }

// cnameConflict returns Njalla's error message when r would share its name
// with a CNAME, or be a CNAME sharing its name with another record. A record
// being edited doesn't conflict with itself.
func cnameConflict(records []njalla.Record, r njalla.Record) string {
	for _, o := range records {
		if o.ID == r.ID || o.Name != r.Name {
			continue
		}
		switch {
		case o.Type == "CNAME" && r.Type != "CNAME":
			return "You can not have both CNAME and " + r.Type + " records."
		case o.Type == "CNAME" || r.Type == "CNAME":
			return "You can not mix CNAME with other records."
		}
	}
	return ""
}

// updateURL builds a Dynamic record's update URL the way Njalla does.
func updateURL(r njalla.Record) string {
	return "https://njal.la/update/?h=" + r.Name + "." + r.Domain + "&k=" + r.Content + "&auto"
}

func indexOf(records []njalla.Record, id string) int {
	return slices.IndexFunc(records, func(r njalla.Record) bool { return r.ID == id })
}

// toWire encodes a record the way the real API does: id as a string, no
// domain field, unset fields left out.
func toWire(r njalla.Record) map[string]any {
	m := map[string]any{"type": r.Type, "name": r.Name}
	if r.ID != "" {
		m["id"] = r.ID
	}
	if r.Content != "" {
		m["content"] = r.Content
	}
	if r.Target != "" {
		m["target"] = r.Target
	}
	if r.Type == "Dynamic" {
		m["update_url"] = r.UpdateURL
		m["current_ips"] = []string{}
	}
	for k, v := range map[string]*int64{"ttl": r.TTL, "prio": r.Prio, "weight": r.Weight, "port": r.Port, "ssh_algorithm": r.SSHAlgorithm, "ssh_type": r.SSHType} {
		if v != nil {
			m[k] = *v
		}
	}
	return m
}

func writeResult(w http.ResponseWriter, id any, result any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "result": result, "id": id})
}

func writeError(w http.ResponseWriter, id any, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "error": map[string]any{"code": code, "message": msg}, "id": id})
}
