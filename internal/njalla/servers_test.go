package njalla_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
	"github.com/free-kittens/terraform-provider-njalla/internal/njalla/njallatest"
)

func TestServerCatalog_OnFake(t *testing.T) {
	ctx := context.Background()
	c := njallatest.NewServer(t, "secret", "a.test").Client()
	types, err := c.ListServerTypes(ctx)
	if err != nil || !slices.Equal(types, njallatest.ServerTypes) {
		t.Fatalf("types = %v, %v", types, err)
	}
	images, err := c.ListServerImages(ctx)
	if err != nil || !slices.Equal(images, njallatest.ServerImages) {
		t.Fatalf("images = %v, %v", images, err)
	}
}

func TestServerLifecycle_OnFake(t *testing.T) {
	ctx := context.Background()
	fake := njallatest.NewServer(t, "secret")
	fake.TaskPolls = 2
	c := fake.Client()
	on := true
	id, task, err := c.AddServer(ctx, njalla.NewServer{Name: "irc", Type: "njalla1", OS: "debian13", SSHKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGZha2Uta2V5LWZvci10ZXN0cy1vbmx5LW5vdC1yZWFs test", Months: 1, Autorenew: &on})
	if err != nil || id == "" || task == "" {
		t.Fatalf("add = %q, %q, %v", id, task, err)
	}
	s, err := c.GetServer(ctx, id)
	if err != nil || s == nil || len(s.IPs) != 0 {
		t.Fatalf("while installing: %+v, %v", s, err)
	}
	if err := c.WaitTask(ctx, task, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	s, err = c.GetServer(ctx, id)
	if err != nil || s == nil || len(s.IPs) != 2 || !s.Autorenew || s.OS != "debian13" {
		t.Fatalf("installed: %+v, %v", s, err)
	}
	name := "irc2"
	if err := c.EditServer(ctx, id, njalla.ServerChanges{Name: &name}); err != nil {
		t.Fatal(err)
	}
	// Like Njalla, the fake answers reset-server with the server, building,
	// and no task.
	if task, err = c.ResetServer(ctx, id, "ubuntu2404", "", "njalla1"); err != nil || task != "" {
		t.Fatalf("reset = %q, %v", task, err)
	}
	if s, err = c.GetServer(ctx, id); err != nil || s == nil || !s.Building() || len(s.IPs) != 2 {
		t.Fatalf("while reinstalling: %+v, %v", s, err)
	}
	for i := 0; s != nil && s.Building() && i < 10; i++ {
		s, err = c.GetServer(ctx, id)
	}
	if err != nil || s == nil || s.Building() || s.Status != "active" || s.OS != "ubuntu2404" {
		t.Fatalf("reinstalled: %+v, %v", s, err)
	}
	if task, err = c.RemoveServer(ctx, id); err != nil || task == "" {
		t.Fatalf("remove = %q, %v", task, err)
	}
	if s, err = c.GetServer(ctx, id); err != nil || s != nil {
		t.Fatalf("after remove: %+v, %v", s, err)
	}
}

// Njalla doesn't document what check-task's status object holds, so the
// state is read from its words.
func TestTaskState(t *testing.T) {
	for raw, want := range map[string]njalla.TaskState{
		`{"id":"t","status":{"status":"done"}}`:              njalla.TaskDone,
		`{"id":"t","status":{"state":"Finished"}}`:           njalla.TaskDone,
		`{"id":"t","status":{"done":true}}`:                  njalla.TaskDone,
		`{"id":"t","status":"completed"}`:                    njalla.TaskDone,
		`{"id":"t","status":{"status":"running"}}`:           njalla.TaskRunning,
		`{"id":"t","status":{}}`:                             njalla.TaskRunning,
		`{"id":"t","status":{"done":false}}`:                 njalla.TaskRunning,
		`{"id":"t","status":{"status":"failed"}}`:            njalla.TaskFailed,
		`{"id":"t","status":{"status":"done","error":true}}`: njalla.TaskFailed,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"1","result":` + raw + `}`))
		}))
		got, err := njalla.New("x", njalla.WithEndpoint(srv.URL)).CheckTask(context.Background(), "t")
		srv.Close()
		if err != nil || got != want {
			t.Errorf("%s: got %v, %v; want %v", raw, got, err, want)
		}
	}
}

// A get-server that answers 403 for a server that is gone, as get-domain
// does for a domain, is read as gone only if the server list agrees.
func TestGetServer_Forbidden(t *testing.T) {
	for name, c := range map[string]struct {
		list    string
		gone    bool
		wantErr bool
	}{
		"not in the list": {`{"result":{"servers":[{"id":"other"}]}}`, true, false},
		"in the list":     {`{"result":{"servers":[{"id":"s1"}]}}`, false, true},
		"list forbidden":  {`{"error":{"code":403,"message":"API Token doesn't allow this call."}}`, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct{ Method string }
				_ = json.NewDecoder(r.Body).Decode(&req)
				if req.Method == "get-server" {
					_, _ = w.Write([]byte(`{"error":{"code":403,"message":"Permission denied."}}`))
					return
				}
				_, _ = w.Write([]byte(c.list))
			}))
			defer srv.Close()
			s, err := njalla.New("x", njalla.WithEndpoint(srv.URL)).GetServer(context.Background(), "s1")
			if (err != nil) != c.wantErr || (s == nil && err == nil) != c.gone {
				t.Fatalf("got %+v, %v", s, err)
			}
		})
	}
}

// A removed server is still in the account, but GetServer treats it as gone.
func TestGetServer_Removed(t *testing.T) {
	ctx := context.Background()
	c := njallatest.NewServer(t, "secret", "a.test").Client()
	id, _, err := c.AddServer(ctx, njalla.NewServer{Name: "x", Type: "njalla1", OS: "debian13", Months: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RemoveServer(ctx, id); err != nil {
		t.Fatal(err)
	}
	if s, err := c.GetServer(ctx, id); err != nil || s != nil {
		t.Fatalf("GetServer = %+v, %v; want nil, nil", s, err)
	}
	list, err := c.ListServers(ctx)
	if err != nil || len(list) != 1 || !list[0].Removed() {
		t.Fatalf("ListServers = %+v, %v; want the server, removed", list, err)
	}
}
