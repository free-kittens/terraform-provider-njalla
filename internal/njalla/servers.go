package njalla

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ListServerTypes returns the server types that can be ordered, such as
// "njalla1". Njalla returns names only: no sizes or prices.
func (c *Client) ListServerTypes(ctx context.Context) ([]string, error) {
	var res struct {
		Types []string `json:"types"`
	}
	if err := c.Call(ctx, "list-server-types", struct{}{}, &res); err != nil {
		return nil, err
	}
	return res.Types, nil
}

// ListServerImages returns the operating system images a server can be
// installed with, such as "debian13". "empty" means no operating system.
func (c *Client) ListServerImages(ctx context.Context) ([]string, error) {
	var res struct {
		Images []string `json:"images"`
	}
	if err := c.Call(ctx, "list-server-images", struct{}{}, &res); err != nil {
		return nil, err
	}
	return res.Images, nil
}

// Server is a virtual server, as get-server and list-servers return it.
// Njalla's documentation leaves the answer out ("..."). The field names
// were checked against the real API on 2026-12-30: status is "building"
// while a server is installed, then "active", and "removed" after
// remove-server; expiry is a date such as "2027-01-30".
type Server struct {
	ID          string
	Name        string
	Type        string
	OS          string
	Status      string
	OSState     string
	Expiry      string
	Autorenew   bool
	SSHKey      string
	ReverseName string
	IPs         []string
}

type wireServer struct {
	ID          flexString   `json:"id"`
	Name        string       `json:"name"`
	Type        string       `json:"type"`
	OS          string       `json:"os"`
	Status      string       `json:"status"`
	OSState     string       `json:"os_state"`
	Expiry      string       `json:"expiry"`
	Autorenew   bool         `json:"autorenew"`
	SSHKey      string       `json:"ssh_key"`
	ReverseName string       `json:"reverse_name"`
	IPs         []flexString `json:"ips"`
}

// Removed reports whether the server was removed. Njalla support said on
// 2026-12-28 that a removed server stays in the account, marked as
// removed, and can be renewed until its paid time runs out. Its status is
// "removed" (seen on 2026-12-30), and it has no addresses left. Any status
// starting with "remov" counts, in case the wording changes.
func (s Server) Removed() bool {
	return strings.HasPrefix(strings.ToLower(s.Status), "remov")
}

// Building reports whether Njalla is still installing the server. While a
// server is created or reinstalled its status is "building" (seen on
// 2026-12-30, with os_state "starting"), then "active".
func (s Server) Building() bool {
	return strings.EqualFold(s.Status, "building")
}

// UnmarshalJSON accepts the id as a string or a number, and null for any
// field.
func (s *Server) UnmarshalJSON(b []byte) error {
	var w wireServer
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	*s = Server{
		ID: string(w.ID), Name: w.Name, Type: w.Type, OS: w.OS, Status: w.Status, OSState: w.OSState,
		Expiry: w.Expiry, Autorenew: w.Autorenew, SSHKey: w.SSHKey, ReverseName: w.ReverseName,
	}
	for _, ip := range w.IPs {
		if ip != "" {
			s.IPs = append(s.IPs, string(ip))
		}
	}
	return nil
}

// NewServer is what add-server takes. Months is the period paid for now, 1
// to 12; Njalla takes the price from the account's wallet.
type NewServer struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	OS        string `json:"os"`
	SSHKey    string `json:"ssh_key,omitempty"`
	Months    int64  `json:"months"`
	Autorenew *bool  `json:"autorenew,omitempty"`
}

// ServerChanges is what edit-server takes. Fields left nil are not sent.
type ServerChanges struct {
	Name        *string `json:"name,omitempty"`
	Type        *string `json:"type,omitempty"`
	SSHKey      *string `json:"ssh_key,omitempty"`
	ReverseName *string `json:"reverse_name,omitempty"`
	Autorenew   *bool   `json:"autorenew,omitempty"`
}

// taskResult is the part of an answer that names a long-running task.
// remove-server documents one; add-server and reset-server may send one.
type taskResult struct {
	ID   flexString `json:"id"`
	Task flexString `json:"task"`
}

// AddServer orders a server and returns its id and, if Njalla started one,
// the task that installs it. This costs money.
func (c *Client) AddServer(ctx context.Context, s NewServer) (id, task string, err error) {
	var res taskResult
	if err := c.Call(ctx, "add-server", s, &res); err != nil {
		return "", "", err
	}
	if res.ID == "" {
		return "", "", fmt.Errorf("add-server returned no server id")
	}
	return string(res.ID), string(res.Task), nil
}

// GetServer returns a server, or nil if it doesn't exist or was removed. A
// server that is gone may be answered with 404 or, like get-domain, with
// 403; on a 403 the server list decides, so that a token without access
// isn't taken for a deleted server. A removed server is still listed, so it
// counts as gone too.
func (c *Client) GetServer(ctx context.Context, id string) (*Server, error) {
	var s Server
	err := c.Call(ctx, "get-server", map[string]string{"id": id}, &s)
	switch {
	case err == nil:
		if s.ID == "" {
			s.ID = id
		}
		if s.Removed() {
			return nil, nil
		}
		return &s, nil
	case IsNotFound(err):
		return nil, nil
	case !isForbidden(err):
		return nil, err
	}
	list, lerr := c.ListServers(ctx)
	if lerr != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id && !list[i].Removed() {
			return nil, err
		}
	}
	return nil, nil
}

// ListServers returns the account's servers.
func (c *Client) ListServers(ctx context.Context) ([]Server, error) {
	var res struct {
		Servers []Server `json:"servers"`
	}
	if err := c.Call(ctx, "list-servers", struct{}{}, &res); err != nil {
		return nil, err
	}
	return res.Servers, nil
}

// EditServer changes a server's name, type, SSH key, reverse name or
// autorenew.
func (c *Client) EditServer(ctx context.Context, id string, ch ServerChanges) error {
	return c.Call(ctx, "edit-server", struct {
		ID string `json:"id"`
		ServerChanges
	}{id, ch}, nil)
}

// ResetServer reinstalls a server with an operating system image. Everything
// on its disk is lost. It returns the task doing it, if Njalla names one. On
// 2026-12-30 Njalla answered with the server itself, its status "building",
// and no task: wait for the server instead (Server.Building).
func (c *Client) ResetServer(ctx context.Context, id, os, sshKey, typ string) (string, error) {
	var res taskResult
	err := c.Call(ctx, "reset-server", map[string]string{"id": id, "os": os, "ssh_key": sshKey, "type": typ}, &res)
	return string(res.Task), err
}

// RemoveServer removes a server, and returns the task doing it. The server
// stays in the account, marked as removed, until its paid time runs out,
// and can be renewed in that time. Njalla doesn't refund the time left.
func (c *Client) RemoveServer(ctx context.Context, id string) (string, error) {
	var res taskResult
	err := c.Call(ctx, "remove-server", map[string]string{"id": id}, &res)
	return string(res.Task), err
}

// TaskState is how far a long-running task has got.
type TaskState int

const (
	TaskRunning TaskState = iota
	TaskDone
	TaskFailed
)

// CheckTask asks how a task is doing. Njalla documents the answer as
// {id, status: object} without saying what the object holds, so the state
// is read from the words in it: "done", "finished", "completed" or
// "success" mean done, "failed" or "error" mean failed, anything else is
// still running. A task Njalla no longer knows (404) is done. On
// 2026-12-30 Njalla answered an unknown task id with status "PENDING", and
// reset-server named no task, so the provider waits for the server itself.
func (c *Client) CheckTask(ctx context.Context, task string) (TaskState, error) {
	var res struct {
		Status json.RawMessage `json:"status"`
	}
	if err := c.Call(ctx, "check-task", map[string]string{"id": task}, &res); err != nil {
		if IsNotFound(err) {
			return TaskDone, nil
		}
		return TaskRunning, err
	}
	var v any
	if len(res.Status) > 0 {
		_ = json.Unmarshal(res.Status, &v)
	}
	return taskState(v), nil
}

func taskState(v any) TaskState {
	state := TaskRunning
	var walk func(key string, v any)
	walk = func(key string, v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, e := range x {
				walk(strings.ToLower(k), e)
			}
		case []any:
			for _, e := range x {
				walk(key, e)
			}
		case bool:
			if x && (key == "done" || key == "finished" || key == "completed") && state != TaskFailed {
				state = TaskDone
			}
			if x && (key == "failed" || key == "error") {
				state = TaskFailed
			}
		case string:
			switch strings.ToLower(x) {
			case "done", "finished", "complete", "completed", "success", "successful", "ok":
				if state != TaskFailed {
					state = TaskDone
				}
			case "failed", "failure", "error", "errored":
				state = TaskFailed
			}
		}
	}
	walk("", v)
	return state
}

// WaitTask polls check-task every interval until the task is done, it
// failed, or ctx ends.
func (c *Client) WaitTask(ctx context.Context, task string, interval time.Duration) error {
	for {
		st, err := c.CheckTask(ctx, task)
		if err != nil {
			return fmt.Errorf("checking task: %w", err)
		}
		switch st {
		case TaskDone:
			return nil
		case TaskFailed:
			return fmt.Errorf("njalla reports that the task failed")
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the task was still running when the wait ended: %w", ctx.Err())
		case <-time.After(interval):
		}
	}
}

func isForbidden(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == 403
}
