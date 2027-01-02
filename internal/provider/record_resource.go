package provider

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

// supportedTypes are the record types the API documents for add-record.
var supportedTypes = []string{"A", "AAAA", "ANAME", "CAA", "CNAME", "DS", "Dynamic", "HTTPS", "MX", "NAPTR", "NS", "PTR", "SRV", "SSHFP", "SVCB", "TLSA", "TXT"}

// Which fields each record type uses, from the API documentation and from
// trying them: a Dynamic record takes a name and a TTL, and Njalla makes
// its update key itself.
var (
	contentTypes = setOf("A", "AAAA", "ANAME", "CAA", "CNAME", "DS", "MX", "NAPTR", "NS", "PTR", "SRV", "SSHFP", "TLSA", "TXT")
	ttlTypes     = setOf("A", "AAAA", "ANAME", "CAA", "CNAME", "DS", "Dynamic", "MX", "NAPTR", "NS", "PTR", "SRV", "SSHFP", "TLSA", "TXT")
	prioTypes    = setOf("HTTPS", "MX", "SRV", "SVCB")
	srvTypes     = setOf("SRV")
	targetTypes  = setOf("HTTPS", "SVCB")
	sshfpTypes   = setOf("SSHFP")
)

func setOf(v ...string) map[string]bool {
	m := make(map[string]bool, len(v))
	for _, s := range v {
		m[s] = true
	}
	return m
}

var (
	_ resource.ResourceWithConfigure      = (*recordResource)(nil)
	_ resource.ResourceWithImportState    = (*recordResource)(nil)
	_ resource.ResourceWithValidateConfig = (*recordResource)(nil)
)

// NewRecordResource returns the njalla_record resource.
func NewRecordResource() resource.Resource { return &recordResource{} }

type recordResource struct {
	client *njalla.Client
}

type recordModel struct {
	ID           types.String `tfsdk:"id"`
	Domain       types.String `tfsdk:"domain"`
	Type         types.String `tfsdk:"type"`
	Name         types.String `tfsdk:"name"`
	Content      types.String `tfsdk:"content"`
	TTL          types.Int64  `tfsdk:"ttl"`
	Priority     types.Int64  `tfsdk:"priority"`
	Weight       types.Int64  `tfsdk:"weight"`
	Port         types.Int64  `tfsdk:"port"`
	Target       types.String `tfsdk:"target"`
	SSHAlgorithm types.Int64  `tfsdk:"ssh_algorithm"`
	SSHType      types.Int64  `tfsdk:"ssh_type"`
	UpdateKey    types.String `tfsdk:"update_key"`
	UpdateURL    types.String `tfsdk:"update_url"`
}

func (r *recordResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_record"
}

func (r *recordResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A DNS record in a domain at Njalla.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:   "Njalla's id for the record.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"domain": schema.StringAttribute{
				Description:   "The domain the record belongs to, for example `example.com`. Case and a trailing dot are ignored. Changing it replaces the record.",
				Required:      true,
				PlanModifiers: []planmodifier.String{sameHostname{}, stringplanmodifier.RequiresReplace()},
			},
			"type": schema.StringAttribute{
				Description: "Record type: " + strings.Join(supportedTypes, ", ") + ". " +
					"Changing it edits the record in place, so the name is never without a record. " +
					"The exception is changing a record into `Dynamic`, which Njalla only allows for new records: " +
					"that replaces it.",
				Required: true,
				// Njalla's edit-record can change the type and keeps the id, so
				// a CNAME can become an A record in one call. It refuses to turn
				// an existing record into a Dynamic one.
				Validators: []validator.String{stringvalidator.OneOf(supportedTypes...)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIf(
					func(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
						resp.RequiresReplace = req.PlanValue.ValueString() == "Dynamic" && req.StateValue.ValueString() != "Dynamic"
					},
					"Changing a record into Dynamic replaces it.",
					"Changing a record into `Dynamic` replaces it.",
				)},
			},
			"name": schema.StringAttribute{
				Description: "Name relative to the domain. Use `@` for the domain itself; an empty name is refused.",
				Required:    true,
				// Njalla refuses an empty name with "Invalid DNS record".
				Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"content": schema.StringAttribute{
				Description: "The record's value. Required for every type except Dynamic, HTTPS and SVCB. " +
					"Write TXT values without surrounding quotes and host names with or without a trailing dot; " +
					"values that mean the same to DNS are treated as equal.",
				Optional: true,
			},
			"ttl": schema.Int64Attribute{
				Description:   "Time to live in seconds. Any value is accepted. When it is not set, a new record gets Njalla's default, 10800 (3 hours). Removing it later keeps the TTL the record has.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"priority": schema.Int64Attribute{
				Description: "Priority. Required for MX, SRV, HTTPS and SVCB.",
				Optional:    true,
			},
			"weight": schema.Int64Attribute{
				Description: "Weight. Required for SRV.",
				Optional:    true,
			},
			"port": schema.Int64Attribute{
				Description: "Port. Required for SRV.",
				Optional:    true,
			},
			"target": schema.StringAttribute{
				Description: "Target. Required for HTTPS and SVCB.",
				Optional:    true,
			},
			"ssh_algorithm": schema.Int64Attribute{
				Description: "SSHFP algorithm: 1 RSA, 2 DSA, 3 ECDSA, 4 Ed25519, 5 XMSS. Required for SSHFP.",
				Optional:    true,
			},
			"ssh_type": schema.Int64Attribute{
				Description: "SSHFP fingerprint type: 1 SHA-1, 2 SHA-256. Required for SSHFP.",
				Optional:    true,
			},
			"update_key": schema.StringAttribute{
				Description: "Dynamic records only: the secret key Njalla made for updating the record. " +
					"Anyone with it can point the name anywhere. It is stored in state.",
				Computed:      true,
				Sensitive:     true,
				PlanModifiers: []planmodifier.String{dynamicValue{}},
			},
			"update_url": schema.StringAttribute{
				Description: "Dynamic records only: the URL that sets the record to the caller's address. " +
					"It contains `update_key` and the name. It is stored in state.",
				Computed:      true,
				Sensitive:     true,
				PlanModifiers: []planmodifier.String{dynamicValue{changesWithName: true}},
			},
		},
	}
}

func (r *recordResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*njalla.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("Expected *njalla.Client, got %T.", req.ProviderData))
		return
	}
	r.client = c
}

// ValidateConfig checks that each record type gets the fields it needs, and
// no fields it can't use, before anything is sent to Njalla.
func (r *recordResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m recordModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() || m.Type.IsUnknown() || m.Type.IsNull() {
		return
	}
	t := m.Type.ValueString()

	type field struct {
		name     string
		set      bool
		unknown  bool
		allowed  map[string]bool
		required map[string]bool
	}
	fields := []field{
		{"content", !m.Content.IsNull(), m.Content.IsUnknown(), contentTypes, contentTypes},
		{"ttl", !m.TTL.IsNull(), m.TTL.IsUnknown(), ttlTypes, nil},
		{"priority", !m.Priority.IsNull(), m.Priority.IsUnknown(), prioTypes, prioTypes},
		{"weight", !m.Weight.IsNull(), m.Weight.IsUnknown(), srvTypes, srvTypes},
		{"port", !m.Port.IsNull(), m.Port.IsUnknown(), srvTypes, srvTypes},
		{"target", !m.Target.IsNull(), m.Target.IsUnknown(), targetTypes, targetTypes},
		{"ssh_algorithm", !m.SSHAlgorithm.IsNull(), m.SSHAlgorithm.IsUnknown(), sshfpTypes, sshfpTypes},
		{"ssh_type", !m.SSHType.IsNull(), m.SSHType.IsUnknown(), sshfpTypes, sshfpTypes},
	}
	for _, f := range fields {
		if f.unknown {
			continue
		}
		if f.set && !f.allowed[t] {
			resp.Diagnostics.AddAttributeError(path.Root(f.name), "Attribute not used by this record type",
				fmt.Sprintf("%s records don't have %s. Remove it.", t, f.name))
		}
		if !f.set && f.required[t] {
			resp.Diagnostics.AddAttributeError(path.Root(f.name), "Missing required attribute",
				fmt.Sprintf("%s records need %s.", t, f.name))
		}
	}
}

// toAPI builds the API record from planned values. Unknown numbers, such as
// a TTL left for Njalla to choose, are left out of the request.
func (m recordModel) toAPI() njalla.Record {
	return njalla.Record{
		ID:           m.ID.ValueString(),
		Domain:       normalizeHostname(m.Domain.ValueString()),
		Type:         m.Type.ValueString(),
		Name:         m.Name.ValueString(),
		Content:      m.Content.ValueString(),
		TTL:          knownInt64(m.TTL),
		Prio:         knownInt64(m.Priority),
		Weight:       knownInt64(m.Weight),
		Port:         knownInt64(m.Port),
		Target:       m.Target.ValueString(),
		SSHAlgorithm: knownInt64(m.SSHAlgorithm),
		SSHType:      knownInt64(m.SSHType),
	}
}

// knownInt64 returns nil for a null or unknown value. ValueInt64Pointer
// returns a pointer to 0 for an unknown one, which sent ttl 0 whenever the
// TTL wasn't set.
func knownInt64(v types.Int64) *int64 {
	if v.IsUnknown() {
		return nil
	}
	return v.ValueInt64Pointer()
}

func (r *recordResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan recordModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	created, err := r.addWaitingForCNAMEConflict(ctx, plan.toAPI())
	if err != nil {
		if isCNAMEConflict(err) {
			resp.Diagnostics.AddError("Creating Njalla record failed",
				fmt.Sprintf("%s\n\nNjalla refuses a CNAME next to any other record with the same name. "+
					"Waited %s for another record on %q to be deleted, but it is still there. "+
					"Remove it, or change its type in place by editing its njalla_record instead of replacing it.",
					err, cnameConflictWait, plan.Name.ValueString()))
			return
		}
		resp.Diagnostics.AddError("Creating Njalla record failed", err.Error())
		return
	}
	// Keep the values as written in the configuration. Only fill in what
	// Njalla decides: the id and, when not set, the TTL.
	plan.ID = types.StringValue(created.ID)
	if plan.TTL.IsUnknown() {
		plan.TTL = types.Int64PointerValue(created.TTL)
	}
	resp.Diagnostics.Append(r.setDynamic(ctx, &plan, created)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *recordResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state recordModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	rec, err := r.client.GetRecord(ctx, normalizeHostname(state.Domain.ValueString()), state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Reading Njalla record failed", err.Error())
		return
	}
	if rec == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, fromAPI(state, *rec))...)
}

// fromAPI copies a record from the API into the model. Where the stored value
// means the same as the one already in state, the state's spelling is kept,
// so a trailing dot or a pair of quotes never shows up as a change. New
// values, as after an import, are stored in canonical form.
func fromAPI(prior recordModel, rec njalla.Record) recordModel {
	t := rec.Type
	m := recordModel{
		ID:     types.StringValue(rec.ID),
		Domain: prior.Domain,
		Type:   types.StringValue(t),
		Name:   keepIfEqual(prior.Name, rec.Name, normalizeName),
	}
	if m.Domain.IsNull() || m.Domain.IsUnknown() {
		m.Domain = types.StringValue(rec.Domain)
	}
	content := types.StringNull()
	if contentTypes[t] {
		content = keepIfEqual(prior.Content, rec.Content, func(v string) string { return normalizeContent(t, v) })
	}
	m.Content = content
	m.TTL = types.Int64PointerValue(onlyFor(ttlTypes, t, rec.TTL))
	m.Priority = types.Int64PointerValue(onlyFor(prioTypes, t, rec.Prio))
	m.Weight = types.Int64PointerValue(onlyFor(srvTypes, t, rec.Weight))
	m.Port = types.Int64PointerValue(onlyFor(srvTypes, t, rec.Port))
	m.SSHAlgorithm = types.Int64PointerValue(onlyFor(sshfpTypes, t, rec.SSHAlgorithm))
	m.SSHType = types.Int64PointerValue(onlyFor(sshfpTypes, t, rec.SSHType))
	m.Target = types.StringNull()
	if targetTypes[t] {
		m.Target = keepIfEqual(prior.Target, rec.Target, normalizeHostname)
	}
	m.UpdateKey, m.UpdateURL = dynamicValues(rec)
	return m
}

// dynamicValues returns a Dynamic record's update key, which Njalla sends as
// its content, and its update URL. Both are null for other types.
func dynamicValues(rec njalla.Record) (key, url types.String) {
	if rec.Type != "Dynamic" {
		return types.StringNull(), types.StringNull()
	}
	return optString(rec.Content), optString(rec.UpdateURL)
}

// setDynamic fills in the update key and URL after a create or an edit. If
// Njalla's answer leaves them out, the record is read back.
func (r *recordResource) setDynamic(ctx context.Context, m *recordModel, rec njalla.Record) diag.Diagnostics {
	var diags diag.Diagnostics
	if rec.Type == "Dynamic" && (rec.Content == "" || rec.UpdateURL == "") {
		got, err := r.client.GetRecord(ctx, normalizeHostname(m.Domain.ValueString()), m.ID.ValueString())
		if err != nil || got == nil {
			diags.AddError("Reading Njalla record failed", fmt.Sprintf("Njalla didn't return the update key and URL of record %s, and reading it back failed: %v", m.ID.ValueString(), err))
			return diags
		}
		rec = *got
	}
	m.UpdateKey, m.UpdateURL = dynamicValues(rec)
	return diags
}

// dynamicValue plans update_key and update_url: null unless the record is
// Dynamic, the value in state while it can't change, otherwise unknown. The
// key never changes once Njalla has made it; the URL contains the name, so
// it changes with a rename.
type dynamicValue struct{ changesWithName bool }

func (m dynamicValue) Description(context.Context) string {
	return "Set by Njalla for Dynamic records."
}

func (m dynamicValue) MarkdownDescription(ctx context.Context) string { return m.Description(ctx) }

func (m dynamicValue) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	var typ types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("type"), &typ)...)
	if resp.Diagnostics.HasError() || typ.IsUnknown() {
		return
	}
	if typ.ValueString() != "Dynamic" {
		resp.PlanValue = types.StringNull()
		return
	}
	if req.State.Raw.IsNull() || req.StateValue.IsNull() || req.StateValue.IsUnknown() {
		return // new record: Njalla decides
	}
	if m.changesWithName {
		var planName, stateName types.String
		resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("name"), &planName)...)
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("name"), &stateName)...)
		if resp.Diagnostics.HasError() || !planName.Equal(stateName) {
			return
		}
	}
	resp.PlanValue = req.StateValue
}

func keepIfEqual(prior types.String, remote string, norm func(string) string) types.String {
	if !prior.IsNull() && !prior.IsUnknown() && norm(prior.ValueString()) == norm(remote) {
		return prior
	}
	return types.StringValue(norm(remote))
}

// onlyFor returns v if record type t uses the field, so values the API sends
// for fields a type doesn't have never cause a diff.
func onlyFor(usedBy map[string]bool, t string, v *int64) *int64 {
	if !usedBy[t] {
		return nil
	}
	return v
}

func (r *recordResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state recordModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.ID = state.ID
	edited, err := r.client.EditRecord(ctx, plan.toAPI())
	if err != nil {
		resp.Diagnostics.AddError("Updating Njalla record failed", err.Error())
		return
	}
	if plan.TTL.IsUnknown() {
		plan.TTL = types.Int64PointerValue(edited.TTL)
	}
	resp.Diagnostics.Append(r.setDynamic(ctx, &plan, edited)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *recordResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state recordModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	domain, id := normalizeHostname(state.Domain.ValueString()), state.ID.ValueString()
	err := r.client.RemoveRecord(ctx, domain, id)
	if err == nil {
		return
	}
	// A record that is already gone is a 404 "not found". Either way, if the
	// record no longer exists, the delete did what it was asked to do.
	var apiErr *njalla.Error
	if errors.As(err, &apiErr) && apiErr.Code == 404 {
		return
	}
	if rec, getErr := r.client.GetRecord(ctx, domain, id); getErr == nil && rec == nil {
		return
	}
	resp.Diagnostics.AddError("Deleting Njalla record failed", err.Error())
}

// ImportState accepts:
//
//	<domain>/<id>
//	<domain>/<type>/<name>
//	<domain>/<type>/<name>/<content>
//
// The last two look the record up, so you don't need to find Njalla's id
// first. Content is only needed when several records share a type and name.
func (r *recordResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.SplitN(req.ID, "/", 4)
	if slices.Contains(parts, "") || len(parts) < 2 {
		resp.Diagnostics.AddError("Invalid import id", importHelp(req.ID))
		return
	}
	domain := normalizeHostname(parts[0])
	id := parts[1]
	if len(parts) >= 3 {
		var diags diag.Diagnostics
		id, diags = r.findRecord(ctx, domain, parts[1:])
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("domain"), domain)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
}

func (r *recordResource) findRecord(ctx context.Context, domain string, key []string) (string, diag.Diagnostics) {
	var diags diag.Diagnostics
	typ := njalla.CanonicalType(key[0])
	name := normalizeName(key[1])
	records, err := r.client.ListRecords(ctx, domain)
	if err != nil {
		diags.AddError("Listing Njalla records failed", err.Error())
		return "", diags
	}
	var matches []njalla.Record
	for _, rec := range records {
		if rec.Type != typ || normalizeName(rec.Name) != name {
			continue
		}
		if len(key) == 3 && normalizeContent(typ, rec.Content) != normalizeContent(typ, key[2]) {
			continue
		}
		matches = append(matches, rec)
	}
	switch len(matches) {
	case 1:
		return matches[0].ID, diags
	case 0:
		diags.AddError("Record not found", fmt.Sprintf("No %s record named %q in %s matches %q.", typ, key[1], domain, strings.Join(key, "/")))
	default:
		var opts []string
		for _, m := range matches {
			opts = append(opts, fmt.Sprintf("  %s/%s   (content %q)", domain, m.ID, m.Content))
		}
		diags.AddError("More than one record matches",
			fmt.Sprintf("Add the content to the import id, as <domain>/<type>/<name>/<content>, or use one of these ids:\n%s", strings.Join(opts, "\n")))
	}
	return "", diags
}

func importHelp(got string) string {
	return fmt.Sprintf("Got %q. Use one of:\n  <domain>/<id>\n  <domain>/<type>/<name>\n  <domain>/<type>/<name>/<content>", got)
}

// cnameConflictWait is how long Create keeps trying when Njalla refuses a
// record because a CNAME and another record would share a name. A variable
// so tests can shorten it.
var cnameConflictWait = 30 * time.Second

// isCNAMEConflict reports whether Njalla refused a record because a CNAME
// can't share its name with other records. The real API answers 400 with
// "You can not have both CNAME and A records." or "You can not mix CNAME
// with other records."
func isCNAMEConflict(err error) bool {
	var apiErr *njalla.Error
	return errors.As(err, &apiErr) && apiErr.Code == 400 && strings.Contains(apiErr.Message, "CNAME")
}

// addWaitingForCNAMEConflict adds a record. When one resource replaces
// another on the same name, for example a CNAME replaced by an A record,
// OpenTofu and Terraform delete the old record and create the new one at the
// same time. If the create comes first, Njalla refuses it, so keep trying
// until the delete has happened or cnameConflictWait has passed.
func (r *recordResource) addWaitingForCNAMEConflict(ctx context.Context, rec njalla.Record) (njalla.Record, error) {
	deadline := time.Now().Add(cnameConflictWait)
	wait := 500 * time.Millisecond
	for {
		created, err := r.client.AddRecord(ctx, rec)
		if err == nil || !isCNAMEConflict(err) || time.Now().Add(wait).After(deadline) {
			return created, err
		}
		tflog.Debug(ctx, "Njalla refused the record because of a CNAME on the same name; waiting for a delete")
		select {
		case <-ctx.Done():
			return njalla.Record{}, ctx.Err()
		case <-time.After(wait):
		}
		wait = min(wait*2, 4*time.Second)
	}
}
