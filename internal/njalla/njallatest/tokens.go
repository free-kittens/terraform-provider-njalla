package njallatest

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/netip"
	"slices"
	"time"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

// The token methods do what Njalla's did on 2026-12-28 (see njalla.Token):
// add-token returns the token with its key; edit-token only changes the
// fields it is sent, and an empty list removes a limit; both drop, without
// an error, domains not in the account, servers (the fake has none),
// unknown methods and addresses that aren't IPs or networks.

func (s *Server) handleToken(w http.ResponseWriter, id any, method string, raw json.RawMessage) {
	var in map[string]json.RawMessage
	_ = json.Unmarshal(raw, &in)
	var key string
	_ = json.Unmarshal(in["key"], &key)
	switch method {
	case "list-tokens":
		out := make([]njalla.Token, 0, len(s.tokenOrder))
		for _, k := range s.tokenOrder {
			out = append(out, *s.tokens[k])
		}
		writeResult(w, id, map[string]any{"tokens": out})
	case "add-token":
		b := make([]byte, 20)
		_, _ = rand.Read(b)
		t := &njalla.Token{Key: hex.EncodeToString(b), Created: time.Now().UTC().Format(time.RFC3339)}
		s.applyToken(t, in)
		s.tokens[t.Key] = t
		s.tokenOrder = append(s.tokenOrder, t.Key)
		writeResult(w, id, t)
	case "edit-token", "remove-token":
		t, ok := s.tokens[key]
		if !ok {
			writeError(w, id, 400, "No token with key: "+key)
			return
		}
		if method == "edit-token" {
			s.applyToken(t, in)
			writeResult(w, id, t)
			return
		}
		delete(s.tokens, key)
		s.tokenOrder = slices.DeleteFunc(s.tokenOrder, func(k string) bool { return k == key })
		writeResult(w, id, map[string]any{"comment": t.Comment, "key": t.Key, "status": "removed"})
	}
}

// applyToken sets the fields in the request, dropping what Njalla drops.
func (s *Server) applyToken(t *njalla.Token, in map[string]json.RawMessage) {
	if c, ok := in["comment"]; ok {
		_ = json.Unmarshal(c, &t.Comment)
	}
	set := func(field string, dst *[]string, keep func(string) bool) {
		raw, ok := in[field]
		if !ok {
			return
		}
		var v []string
		_ = json.Unmarshal(raw, &v)
		v = slices.DeleteFunc(v, func(x string) bool { return !keep(x) })
		if len(v) == 0 {
			v = nil
		}
		*dst = v
	}
	any := func(string) bool { return true }
	set("from", &t.From, func(x string) bool {
		_, err1 := netip.ParseAddr(x)
		_, err2 := netip.ParsePrefix(x)
		return err1 == nil || err2 == nil
	})
	set("allowed_domains", &t.Domains, func(x string) bool { _, ok := s.info[x]; return ok })
	set("allowed_servers", &t.Servers, func(string) bool { return false })
	set("allowed_methods", &t.Methods, func(x string) bool { return slices.Contains(njalla.Methods, x) })
	set("allowed_prefixes", &t.Prefixes, any)
	set("allowed_types", &t.Types, any)
}
