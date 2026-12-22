package njalla

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Record is a DNS record. Optional numeric fields are pointers so that "not
// set" and 0 (a valid MX priority) stay different.
type Record struct {
	ID           string `json:"id,omitempty"`
	Domain       string `json:"domain,omitempty"`
	Type         string `json:"type"`
	Name         string `json:"name"`
	Content      string `json:"content,omitempty"`
	TTL          *int64 `json:"ttl,omitempty"`
	Prio         *int64 `json:"prio,omitempty"`
	Weight       *int64 `json:"weight,omitempty"`
	Port         *int64 `json:"port,omitempty"`
	Target       string `json:"target,omitempty"`
	SSHAlgorithm *int64 `json:"ssh_algorithm,omitempty"`
	SSHType      *int64 `json:"ssh_type,omitempty"`
	// UpdateURL is set by Njalla on Dynamic records. It contains the
	// record's secret update key, which Njalla returns in Content.
	UpdateURL string `json:"update_url,omitempty"`
}

// CanonicalType spells a record type the way the API documents it:
// upper case, except "Dynamic".
func CanonicalType(t string) string {
	if strings.EqualFold(t, "Dynamic") {
		return "Dynamic"
	}
	return strings.ToUpper(t)
}

// The API documentation says ids are strings, but JSON APIs often send
// numbers. Decoding accepts both, for ids and for numeric fields.
type wireRecord struct {
	ID           flexString `json:"id"`
	Domain       string     `json:"domain"`
	Type         string     `json:"type"`
	Name         string     `json:"name"`
	Content      string     `json:"content"`
	TTL          *flexInt   `json:"ttl"`
	Prio         *flexInt   `json:"prio"`
	Weight       *flexInt   `json:"weight"`
	Port         *flexInt   `json:"port"`
	Target       string     `json:"target"`
	SSHAlgorithm *flexInt   `json:"ssh_algorithm"`
	SSHType      *flexInt   `json:"ssh_type"`
	UpdateURL    string     `json:"update_url"`
}

// UnmarshalJSON accepts ids and numbers as either JSON strings or numbers.
func (r *Record) UnmarshalJSON(b []byte) error {
	var w wireRecord
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	*r = Record{
		ID:           string(w.ID),
		Domain:       w.Domain,
		Type:         CanonicalType(w.Type),
		Name:         w.Name,
		Content:      w.Content,
		TTL:          w.TTL.ptr(),
		Prio:         w.Prio.ptr(),
		Weight:       w.Weight.ptr(),
		Port:         w.Port.ptr(),
		Target:       w.Target,
		SSHAlgorithm: w.SSHAlgorithm.ptr(),
		SSHType:      w.SSHType.ptr(),
		UpdateURL:    w.UpdateURL,
	}
	return nil
}

type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*f = ""
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = flexString(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return fmt.Errorf("expected string or number, got %s", b)
	}
	*f = flexString(n.String())
	return nil
}

// flexInt is a number sent as a JSON number, a numeric string, "" or null.
type flexInt struct {
	v     int64
	valid bool
}

func (f *flexInt) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*f = flexInt{}
		return nil
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return fmt.Errorf("expected integer, got %s", b)
	}
	*f = flexInt{v: v, valid: true}
	return nil
}

func (f *flexInt) ptr() *int64 {
	if f == nil || !f.valid {
		return nil
	}
	v := f.v
	return &v
}

// ListRecords returns all DNS records of a domain.
func (c *Client) ListRecords(ctx context.Context, domain string) ([]Record, error) {
	var res struct {
		Records []Record `json:"records"`
	}
	if err := c.Call(ctx, "list-records", map[string]string{"domain": domain}, &res); err != nil {
		return nil, err
	}
	for i := range res.Records {
		res.Records[i].Domain = domain
	}
	return res.Records, nil
}

// GetRecord returns one record, or nil if the domain has no record with that id.
func (c *Client) GetRecord(ctx context.Context, domain, id string) (*Record, error) {
	records, err := c.ListRecords(ctx, domain)
	if err != nil {
		return nil, err
	}
	for i := range records {
		if records[i].ID == id {
			return &records[i], nil
		}
	}
	return nil, nil
}

// AddRecord creates a record and returns it as stored, with its new id.
func (c *Client) AddRecord(ctx context.Context, r Record) (Record, error) {
	r.ID = ""
	var out Record
	if err := c.Call(ctx, "add-record", r, &out); err != nil {
		return Record{}, err
	}
	if out.ID == "" {
		return Record{}, fmt.Errorf("add-record returned no record id")
	}
	out.Domain = r.Domain
	return out, nil
}

// EditRecord replaces the fields of an existing record. The API does not
// return the id, so it is copied from the request.
func (c *Client) EditRecord(ctx context.Context, r Record) (Record, error) {
	if r.ID == "" {
		return Record{}, fmt.Errorf("edit-record needs a record id")
	}
	var out Record
	if err := c.Call(ctx, "edit-record", r, &out); err != nil {
		return Record{}, err
	}
	out.ID = r.ID
	out.Domain = r.Domain
	return out, nil
}

// RemoveRecord deletes a record by id.
func (c *Client) RemoveRecord(ctx context.Context, domain, id string) error {
	return c.Call(ctx, "remove-record", map[string]string{"domain": domain, "id": id}, nil)
}
