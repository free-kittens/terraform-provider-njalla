package njallatest

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

type fakeServer struct {
	njalla.Server
	n        int    // its number, for its addresses
	task     string // the task installing it, until it is done
	building int    // how many more reads show it reinstalling
}

type serverParams struct {
	ID          string  `json:"id"`
	Name        *string `json:"name"`
	Type        *string `json:"type"`
	OS          *string `json:"os"`
	SSHKey      *string `json:"ssh_key"`
	ReverseName *string `json:"reverse_name"`
	Autorenew   *bool   `json:"autorenew"`
	Months      *int64  `json:"months"`
}

// handleServer answers the server methods. Called with s.mu held.
func (s *Server) handleServer(w http.ResponseWriter, req request) {
	var p serverParams
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &p); err != nil {
			writeError(w, req.ID, 400, "invalid params: "+err.Error())
			return
		}
	}

	if p.SSHKey != nil && !validKey(*p.SSHKey) {
		writeError(w, req.ID, 400, "You have to provide a valid SSH Key.")
		return
	}

	switch req.Method {
	case "list-servers":
		out := make([]map[string]any, 0, len(s.servers))
		for _, f := range s.servers {
			out = append(out, toWireServer(s.serverView(f)))
		}
		slices.SortFunc(out, func(a, b map[string]any) int { return cmpString(a["id"], b["id"]) })
		writeResult(w, req.ID, map[string]any{"servers": out})
		return
	case "check-task":
		left, ok := s.tasks[p.ID]
		if !ok {
			writeError(w, req.ID, 404, "not found")
			return
		}
		if left > 0 {
			s.tasks[p.ID] = left - 1
			writeResult(w, req.ID, map[string]any{"id": p.ID, "status": map[string]any{"status": "running"}})
			return
		}
		writeResult(w, req.ID, map[string]any{"id": p.ID, "status": map[string]any{"status": "done"}})
		return
	case "add-server":
		switch {
		case p.Name == nil || *p.Name == "":
			writeError(w, req.ID, 400, "Name needed.")
			return
		case p.Type == nil || !slices.Contains(ServerTypes, *p.Type):
			writeError(w, req.ID, 400, "Invalid server type.")
			return
		case p.OS == nil || !slices.Contains(ServerImages, *p.OS):
			writeError(w, req.ID, 400, "Invalid os.")
			return
		case p.Months == nil || *p.Months < 1 || *p.Months > 12:
			writeError(w, req.ID, 400, "Invalid months.")
			return
		}
		s.nextID++
		f := &fakeServer{n: s.nextID, Server: njalla.Server{
			ID: fmt.Sprintf("fakesrv%06d", s.nextID), Name: *p.Name, Type: *p.Type, OS: *p.OS,
			Expiry: time.Now().UTC().AddDate(0, int(*p.Months), 0).Format(time.DateOnly), Status: "active",
		}}
		if p.SSHKey != nil {
			f.SSHKey = *p.SSHKey
		}
		if p.Autorenew != nil {
			f.Autorenew = *p.Autorenew
		}
		f.task = s.newTask()
		s.servers[f.ID] = f
		writeResult(w, req.ID, map[string]any{"id": f.ID, "task": f.task})
		return
	}

	f, ok := s.servers[p.ID]
	if !ok {
		writeError(w, req.ID, 404, "not found")
		return
	}
	switch req.Method {
	case "get-server":
		writeResult(w, req.ID, toWireServer(s.serverView(f)))
	case "edit-server":
		if p.Type != nil && !slices.Contains(ServerTypes, *p.Type) {
			writeError(w, req.ID, 400, "Invalid server type.")
			return
		}
		// Njalla's edit-server only upgrades. A downgrade goes through
		// reset-server, which reinstalls the server (Njalla's guide to
		// managing servers programmatically, 2026-12-28). The exact error
		// isn't known.
		if p.Type != nil && *p.Type < f.Type {
			writeError(w, req.ID, 400, "Only upgrades are possible with edit-server.")
			return
		}
		if p.Type != nil {
			f.Expiry = shiftExpiry(f.Expiry, f.Type, *p.Type)
		}
		for dst, src := range map[*string]*string{&f.Name: p.Name, &f.Type: p.Type, &f.SSHKey: p.SSHKey, &f.ReverseName: p.ReverseName} {
			if src != nil {
				*dst = *src
			}
		}
		if p.Autorenew != nil {
			f.Autorenew = *p.Autorenew
		}
		writeResult(w, req.ID, toWireServer(s.serverView(f)))
	case "reset-server":
		if p.OS == nil || !slices.Contains(ServerImages, *p.OS) {
			writeError(w, req.ID, 400, "Invalid os.")
			return
		}
		f.OS = *p.OS
		if p.SSHKey != nil {
			f.SSHKey = *p.SSHKey
		}
		if p.Type != nil && *p.Type != "" {
			f.Expiry = shiftExpiry(f.Expiry, f.Type, *p.Type)
			f.Type = *p.Type
		}
		// Njalla answers with the server, building, and names no task
		// (2026-12-30). The addresses stay.
		f.building = s.TaskPolls + 1
		writeResult(w, req.ID, toWireServer(s.serverView(f)))
	case "remove-server":
		// Njalla keeps a removed server in the account, marked as removed,
		// until its paid time runs out.
		f.Status = "removed"
		writeResult(w, req.ID, map[string]any{"task": s.newTask()})
	default:
		writeError(w, req.ID, 404, "Method not found")
	}
}

// validKey reports whether key is a well-formed SSH public key: the data
// starts with the key's type, and every part has the length it says it has.
// Njalla refused a key that was two bytes short in edit-server (2027-01-02);
// the fake assumes add-server and reset-server do the same. No key is fine.
func validKey(key string) bool {
	if key == "" {
		return true
	}
	f := strings.Fields(key)
	if len(f) < 2 {
		return false
	}
	b, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(f[1], "="))
	if err != nil {
		return false
	}
	var parts []string
	for len(b) > 0 {
		if len(b) < 4 {
			return false
		}
		n := uint64(binary.BigEndian.Uint32(b))
		if b = b[4:]; uint64(len(b)) < n {
			return false
		}
		parts, b = append(parts, string(b[:n])), b[n:]
	}
	return len(parts) >= 2 && parts[0] == f[0]
}

func (s *Server) newTask() string {
	s.nextID++
	id := fmt.Sprintf("faketask%06d", s.nextID)
	s.tasks[id] = s.TaskPolls
	return id
}

// serverView is the server as the API shows it: while its task runs it has
// no addresses and its OS is being installed. Called with s.mu held.
func (s *Server) serverView(f *fakeServer) njalla.Server {
	v := f.Server
	if left, ok := s.tasks[f.task]; ok && left > 0 && v.Status != "removed" {
		v.Status, v.OSState = "building", "starting"
		return v
	}
	v.OSState = "running"
	v.IPs = []string{fmt.Sprintf("192.0.2.%d", f.n%250+1), fmt.Sprintf("2001:db8::%x", f.n)}
	if f.building > 0 && v.Status != "removed" {
		f.building--
		v.Status, v.OSState = "building", "starting"
	}
	return v
}

// shiftExpiry moves a server's expiry when its type changes: the time paid
// for is spent faster on a larger type. Njalla moved it from 2027-01-30 to
// 2027-01-15 for njalla1 to njalla2, and back to 2027-01-31 (2026-12-30).
// The fake moves it two weeks per size.
func shiftExpiry(expiry, from, to string) string {
	t, err := time.Parse(time.DateOnly, expiry)
	a, errA := strconv.Atoi(strings.TrimPrefix(from, "njalla"))
	b, errB := strconv.Atoi(strings.TrimPrefix(to, "njalla"))
	if err != nil || errA != nil || errB != nil {
		return expiry
	}
	return t.AddDate(0, 0, 14*(a-b)).Format(time.DateOnly)
}

func toWireServer(v njalla.Server) map[string]any {
	ips := v.IPs
	if ips == nil {
		ips = []string{}
	}
	return map[string]any{
		"id": v.ID, "name": v.Name, "type": v.Type, "os": v.OS, "status": v.Status, "os_state": v.OSState,
		"expiry": v.Expiry, "autorenew": v.Autorenew, "ssh_key": v.SSHKey, "reverse_name": v.ReverseName, "ips": ips,
	}
}

func cmpString(a, b any) int {
	x, y := fmt.Sprint(a), fmt.Sprint(b)
	switch {
	case x < y:
		return -1
	case x > y:
		return 1
	}
	return 0
}
