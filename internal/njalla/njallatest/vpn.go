package njallatest

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

// The VPN methods follow Njalla's API docs and what list-vpns and get-vpn
// returned for a real VPN on 2026-12-28: a 32-character id, an expiry date,
// a status, and a WireGuard configuration in get-vpn only. With keys Njalla
// made, the configuration holds a 32-byte private key; once a public key is
// set, its PrivateKey line holds a 24-character placeholder instead (seen on
// 2026-12-28). What add-vpn and edit-vpn return beyond the id is assumed.

type fakeVPN struct {
	njalla.VPN
	publicKey string
}

func (s *Server) handleVPN(w http.ResponseWriter, id any, method string, raw json.RawMessage) {
	var in map[string]any
	_ = json.Unmarshal(raw, &in)
	str := func(k string) string { v, _ := in[k].(string); return v }
	if method == "list-vpns" {
		out := []njalla.VPN{}
		for _, v := range s.vpnOrder {
			x := s.vpns[v].VPN
			x.WireGuard = ""
			out = append(out, x)
		}
		writeResult(w, id, map[string]any{"vpns": out})
		return
	}
	if method == "add-vpn" {
		name := str("name")
		if name == "" {
			writeError(w, id, 400, "name is required")
			return
		}
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		v := &fakeVPN{VPN: njalla.VPN{ID: hex.EncodeToString(b), Name: name, Expiry: "2027-01-28", Status: "active"}}
		v.Autorenew, _ = in["autorenew"].(bool)
		v.WireGuard = wireGuardConfig("")
		s.vpns[v.ID] = v
		s.vpnOrder = append(s.vpnOrder, v.ID)
		writeResult(w, id, map[string]any{"id": v.ID})
		return
	}
	v, ok := s.vpns[str("id")]
	if !ok {
		writeError(w, id, 404, "VPN not found")
		return
	}
	switch method {
	case "get-vpn":
		writeResult(w, id, v.VPN)
	case "edit-vpn":
		if n, ok := in["name"].(string); ok {
			v.Name = n
		}
		if a, ok := in["autorenew"].(bool); ok {
			v.Autorenew = a
		}
		if k, ok := in["publickey"]; ok {
			key, _ := k.(string)
			v.publicKey = key
			v.WireGuard = wireGuardConfig(key)
		}
		writeResult(w, id, v.VPN)
	case "remove-vpn":
		delete(s.vpns, v.ID)
		for i, x := range s.vpnOrder {
			if x == v.ID {
				s.vpnOrder = append(s.vpnOrder[:i], s.vpnOrder[i+1:]...)
				break
			}
		}
		writeResult(w, id, map[string]any{})
	}
}

// wireGuardConfig makes a client configuration. Without a public key of the
// user's own, it holds a private key, as Njalla's does; with one, a
// placeholder.
func wireGuardConfig(publicKey string) string {
	key := "<your private key here>!"[:24] // a placeholder, as Njalla's
	if publicKey == "" {
		b := make([]byte, 32)
		_, _ = rand.Read(b)
		key = base64.StdEncoding.EncodeToString(b)
	}
	lines := []string{"[Interface]", "PrivateKey = " + key}
	lines = append(lines, "Address = 10.13.0.2/32", "", "[Peer]", "PublicKey = fakeServerKey", "Endpoint = vpn.example.test:51820")
	return strings.Join(lines, "\n")
}
