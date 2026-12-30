package provider

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

var (
	_ resource.ResourceWithConfigure   = (*serverResource)(nil)
	_ resource.ResourceWithImportState = (*serverResource)(nil)
	_ resource.ResourceWithModifyPlan  = (*serverResource)(nil)
)

// How long the provider waits for Njalla to install or remove a server, and
// how often it asks. Tests make the interval short.
var (
	serverWait = 20 * time.Minute
	serverPoll = 10 * time.Second
)

// NewServerResource returns the njalla_server resource.
func NewServerResource() resource.Resource { return &serverResource{} }

type serverResource struct{ client *njalla.Client }

type serverModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Type        types.String `tfsdk:"type"`
	OS          types.String `tfsdk:"os"`
	SSHKey      types.String `tfsdk:"ssh_key"`
	Months      types.Int64  `tfsdk:"months"`
	Autorenew   types.Bool   `tfsdk:"autorenew"`
	ReverseName types.String `tfsdk:"reverse_name"`
	Status      types.String `tfsdk:"status"`
	OSState     types.String `tfsdk:"os_state"`
	Expiry      types.String `tfsdk:"expiry"`
	IPs         types.List   `tfsdk:"ips"`
	IPv4        types.String `tfsdk:"ipv4_address"`
	IPv6        types.String `tfsdk:"ipv6_address"`
}

func (r *serverResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_server"
}

func (r *serverResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		Description: "A virtual server at Njalla. **Servers cost money**: creating one pays for `months` " +
			"from your Njalla wallet. Destroying one removes it without a refund: Njalla keeps it in your account, " +
			"marked as removed, and it can be renewed in the Njalla panel until its paid time runs out. " +
			"Changing `os` reinstalls the server, which also deletes everything on it.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "The server's id at Njalla.",
				PlanModifiers: keep,
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The server's name in the Njalla panel. Changing it renames the server in place.",
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"type": schema.StringAttribute{
				Required: true,
				Description: "The server type, such as `njalla1`. The `njalla_server_types` data source lists them; " +
					"sizes and prices are on Njalla's website. A larger type upgrades the server in place, which moves its " +
					"expiry earlier. A smaller type reinstalls it, which deletes everything on its disk and moves its " +
					"expiry later; Njalla can only downgrade a server that way.",
				Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"os": schema.StringAttribute{
				Required: true,
				Description: "The operating system image, such as `debian13`. The `njalla_server_images` data source " +
					"lists them; `empty` means none. Changing it reinstalls the server with Njalla's reset-server, " +
					"which deletes everything on its disk. The plan warns when it will.",
				Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"ssh_key": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Description: "The SSH public key Njalla installs for root, in OpenSSH format " +
					"(`ssh-ed25519 AAAA... comment`). It is used when the operating system is installed or " +
					"reinstalled. Changing it later updates it at Njalla, but Njalla doesn't say whether a " +
					"running server is changed too, so manage keys on the server itself after that. It is a " +
					"public key and is shown in plans; never put a private key here.",
				Validators:    []validator.String{sshPublicKey{}},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown(), sameSSHKey{}},
			},
			"months": schema.Int64Attribute{
				Optional: true,
				Description: "How many months to pay for when the server is created, 1 to 12. Defaults to 1. " +
					"Only used when the server is created: changing it later changes nothing at Njalla. " +
					"The provider never renews a server; set `autorenew` for that.",
				Validators: []validator.Int64{int64validator.Between(1, 12)},
			},
			"autorenew": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				Description: "Whether Njalla renews the server from your wallet when it expires. " +
					"Left out, Njalla's setting is kept and read.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"reverse_name": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Description: "The reverse DNS (PTR) name of the server's addresses, such as `irc.example.com`. " +
					"Mail and IRC servers usually need one that matches their forward DNS. Left out, " +
					"Njalla's setting is kept and read.",
				PlanModifiers: keep,
			},
			"status": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: keep,
				Description:   "The server's status as Njalla reports it, for example `running`.",
			},
			"os_state": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: keep,
				Description:   "The state of the operating system installation as Njalla reports it.",
			},
			"expiry": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: keep,
				Description:   "When the paid period ends, as Njalla reports it.",
			},
			"ips": schema.ListAttribute{
				Computed:      true,
				ElementType:   types.StringType,
				Description:   "All of the server's IP addresses, in the order Njalla lists them.",
				PlanModifiers: []planmodifier.List{listplanmodifier.UseStateForUnknown()},
			},
			"ipv4_address": schema.StringAttribute{
				Computed:      true,
				Description:   "The server's first IPv4 address, for `A` records and SSH.",
				PlanModifiers: keep,
			},
			"ipv6_address": schema.StringAttribute{
				Computed:      true,
				Description:   "The server's first IPv6 address, for `AAAA` records.",
				PlanModifiers: keep,
			},
		},
	}
}

func (r *serverResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// ModifyPlan says in the plan when it will cost money or delete data.
func (r *serverResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		var state serverModel
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		resp.Diagnostics.AddWarning("Destroying a server removes it",
			fmt.Sprintf("Applying this removes server %s (%s). Njalla doesn't refund the time left, but keeps the "+
				"server in your account, marked as removed, until it expires; it can be renewed in the Njalla "+
				"panel until then. The provider turns autorenew off first, so a removed server isn't renewed.",
				state.Name.ValueString(), state.ID.ValueString()))
		return
	}
	var plan serverModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if req.State.Raw.IsNull() {
		months := int64(1)
		if !plan.Months.IsNull() && !plan.Months.IsUnknown() {
			months = plan.Months.ValueInt64()
		}
		resp.Diagnostics.AddWarning("Creating a server costs money",
			fmt.Sprintf("Applying this orders a server from Njalla and pays for %d month(s) from your wallet.", months))
		return
	}
	var state serverModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	name, id := state.Name.ValueString(), state.ID.ValueString()
	if known(plan.Type) && !plan.Type.Equal(state.Type) {
		from, to := state.Type.ValueString(), plan.Type.ValueString()
		if isDowngrade(from, to) {
			resp.Diagnostics.AddAttributeWarning(path.Root("type"), "Downgrading reinstalls the server",
				fmt.Sprintf("Applying this reinstalls server %s (%s) as %s instead of %s, because Njalla can only "+
					"downgrade a server by reinstalling it. Everything on its disk is deleted. The server keeps its id "+
					"and addresses, and its expiry moves later: the time paid for is worth more on a smaller type.",
					name, id, to, from))
		} else {
			resp.Diagnostics.AddAttributeWarning(path.Root("type"), "Upgrading moves the expiry earlier",
				fmt.Sprintf("Applying this upgrades server %s (%s) from %s to %s in place. Nothing is paid now: "+
					"the time already paid for is spent faster, so the server expires earlier. A larger disk only "+
					"shows after the server is restarted.", name, id, from, to))
		}
	}
	// Njalla changes these, so they're read after the apply: a type change
	// moves the expiry, and a reinstall also changes the status.
	typeChange := known(plan.Type) && !plan.Type.Equal(state.Type)
	reinstall := (typeChange && isDowngrade(state.Type.ValueString(), plan.Type.ValueString())) ||
		(!plan.OS.IsNull() && !plan.OS.Equal(state.OS))
	if typeChange || reinstall {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("expiry"), types.StringUnknown())...)
	}
	if reinstall {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("status"), types.StringUnknown())...)
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("os_state"), types.StringUnknown())...)
	}
	if plan.OS.IsUnknown() || plan.OS.Equal(state.OS) {
		return
	}
	resp.Diagnostics.AddAttributeWarning(path.Root("os"), "Changing os reinstalls the server",
		fmt.Sprintf("Applying this reinstalls server %s (%s) with %s instead of %s. Everything on its disk is "+
			"deleted. The server itself is kept, so it isn't paid for again.",
			name, id, plan.OS.ValueString(), state.OS.ValueString()))
}

// serverTypeSize returns the number in a type name such as njalla3, which
// grows with the server's size, or false for a name without one.
func serverTypeSize(t string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimPrefix(t, "njalla"))
	return n, err == nil && strings.HasPrefix(t, "njalla")
}

// isDowngrade reports whether going from one type to the other makes the
// server smaller. Njalla's edit-server only upgrades; a downgrade needs
// reset-server, which reinstalls the server. Names without a size count as
// an upgrade, so Njalla's own answer decides.
func isDowngrade(from, to string) bool {
	f, ok1 := serverTypeSize(from)
	t, ok2 := serverTypeSize(to)
	return ok1 && ok2 && t < f
}

func (r *serverResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan serverModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	add := njalla.NewServer{
		Name:   plan.Name.ValueString(),
		Type:   plan.Type.ValueString(),
		OS:     plan.OS.ValueString(),
		SSHKey: strings.TrimSpace(plan.SSHKey.ValueString()),
		Months: 1,
	}
	if !plan.Months.IsNull() {
		add.Months = plan.Months.ValueInt64()
	}
	if known(plan.Autorenew) {
		add.Autorenew = plan.Autorenew.ValueBoolPointer()
	}
	id, task, err := r.client.AddServer(ctx, add)
	if err != nil {
		resp.Diagnostics.AddError("Adding the server failed", err.Error())
		return
	}

	// The server exists and is paid for from here on. Problems after this
	// point are warnings: an error would taint it, and the next apply would
	// delete it and buy another.
	plan.ID = types.StringValue(id)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)

	ctx, cancel := context.WithTimeout(ctx, serverWait)
	defer cancel()
	s := r.waitInstalled(ctx, id, task, &resp.Diagnostics)

	if s != nil && known(plan.ReverseName) && plan.ReverseName.ValueString() != s.ReverseName {
		rn := plan.ReverseName.ValueString()
		if err := r.client.EditServer(ctx, id, njalla.ServerChanges{ReverseName: &rn}); err != nil {
			resp.Diagnostics.AddWarning("Setting the reverse name failed",
				"The server was created, but its reverse name wasn't set: "+err.Error()+". The next apply tries again.")
		} else {
			s.ReverseName = rn
		}
	}
	resp.Diagnostics.Append(setServer(ctx, &plan, s)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

// waitInstalled waits for a server's installation task, if Njalla named
// one, then until it has an address and has stopped building, and returns
// it as last read. Anything that stops it is a warning: the server exists
// either way.
func (r *serverResource) waitInstalled(ctx context.Context, id, task string, diags *diag.Diagnostics) *njalla.Server {
	if task != "" {
		if err := r.client.WaitTask(ctx, task, serverPoll); err != nil {
			diags.AddWarning("The server may not be ready",
				fmt.Sprintf("Njalla's task for server %s didn't finish: %s. The server exists and is in the state; "+
					"refresh or apply again later to read it.", id, err))
		}
	}
	var last *njalla.Server
	for {
		s, err := r.client.GetServer(ctx, id)
		switch {
		case err != nil && ctx.Err() == nil:
			diags.AddWarning("Reading the server failed", fmt.Sprintf("Reading server %s failed: %s.", id, err))
			return last
		case s != nil:
			last = s
			if len(s.IPs) > 0 && !s.Building() {
				return s
			}
		}
		select {
		case <-ctx.Done():
			diags.AddWarning("The server isn't ready yet",
				fmt.Sprintf("Njalla was still installing server %s, or had given it no address, after %s. It is in "+
					"the state; refresh or apply again later to read it.", id, serverWait))
			return last
		case <-time.After(serverPoll):
		}
	}
}

func (r *serverResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state serverModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	s, err := r.client.GetServer(ctx, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Reading the server failed", err.Error())
		return
	}
	if s == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	state.Name = types.StringValue(s.Name)
	state.Type = types.StringValue(s.Type)
	if s.OS != "" {
		state.OS = types.StringValue(s.OS)
	}
	if s.SSHKey != "" && !sameKey(state.SSHKey.ValueString(), s.SSHKey) {
		state.SSHKey = types.StringValue(s.SSHKey)
	}
	if state.SSHKey.IsUnknown() {
		state.SSHKey = types.StringNull()
	}
	state.Autorenew = types.BoolValue(s.Autorenew)
	state.ReverseName = types.StringValue(s.ReverseName)
	resp.Diagnostics.Append(setServer(ctx, &state, s)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// Update edits the server in place, and reinstalls it when os changes.
func (r *serverResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state serverModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := state.ID.ValueString()

	var ch njalla.ServerChanges
	changed := false
	setStr := func(p, s types.String, dst **string) {
		if known(p) && !p.Equal(s) {
			v := p.ValueString()
			*dst, changed = &v, true
		}
	}
	setStr(plan.Name, state.Name, &ch.Name)
	downgrade := known(plan.Type) && isDowngrade(state.Type.ValueString(), plan.Type.ValueString())
	if !downgrade {
		setStr(plan.Type, state.Type, &ch.Type)
	}
	setStr(plan.ReverseName, state.ReverseName, &ch.ReverseName)
	if known(plan.SSHKey) && !sameKey(plan.SSHKey.ValueString(), state.SSHKey.ValueString()) {
		v := strings.TrimSpace(plan.SSHKey.ValueString())
		ch.SSHKey, changed = &v, true
	}
	if known(plan.Autorenew) && !plan.Autorenew.Equal(state.Autorenew) {
		ch.Autorenew, changed = plan.Autorenew.ValueBoolPointer(), true
	}
	if changed {
		if err := r.client.EditServer(ctx, id, ch); err != nil {
			resp.Diagnostics.AddError("Changing the server failed", err.Error())
			return
		}
	}

	// A new os, or a smaller type, needs a reinstall: reset-server takes
	// both.
	var read *njalla.Server
	if !plan.OS.Equal(state.OS) || downgrade {
		task, err := r.client.ResetServer(ctx, id, plan.OS.ValueString(), strings.TrimSpace(plan.SSHKey.ValueString()), plan.Type.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Reinstalling the server failed", err.Error())
			return
		}
		wctx, cancel := context.WithTimeout(ctx, serverWait)
		read = r.waitInstalled(wctx, id, task, &resp.Diagnostics)
		cancel()
	}

	// What Njalla reports keeps its planned value, which is the state's,
	// except what the plan left unknown: the expiry after a type change,
	// the status after a reinstall, and the addresses of a server that had
	// none yet. Those are read now.
	var got serverModel
	pairs := func() [][2]*types.String {
		return [][2]*types.String{{&plan.SSHKey, &got.SSHKey}, {&plan.IPv4, &got.IPv4}, {&plan.IPv6, &got.IPv6},
			{&plan.Status, &got.Status}, {&plan.OSState, &got.OSState}, {&plan.Expiry, &got.Expiry},
			{&plan.ReverseName, &got.ReverseName}}
	}
	if plan.IPs.IsUnknown() || slices.ContainsFunc(pairs(), func(p [2]*types.String) bool { return p[0].IsUnknown() }) {
		if read == nil {
			s, err := r.client.GetServer(ctx, id)
			if err != nil {
				resp.Diagnostics.AddError("Reading the server failed", err.Error())
				return
			}
			read = s
		}
		got = plan
		resp.Diagnostics.Append(setServer(ctx, &got, read)...)
		for _, p := range pairs() {
			if p[0].IsUnknown() {
				*p[0] = *p[1]
			}
		}
		if plan.IPs.IsUnknown() {
			plan.IPs = got.IPs
		}
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *serverResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state serverModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// A removed server stays in the account until it expires. Turn
	// autorenew off first, so Njalla doesn't renew a server that was
	// destroyed. This is done even if the state says it is off already.
	off := false
	if err := r.client.EditServer(ctx, state.ID.ValueString(), njalla.ServerChanges{Autorenew: &off}); err != nil {
		if njalla.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Turning autorenew off failed",
			fmt.Sprintf("The server wasn't removed, so it isn't left removed with autorenew on. Turn autorenew off "+
				"for server %s in the Njalla panel, or try again: %s", state.ID.ValueString(), err))
		return
	}
	task, err := r.client.RemoveServer(ctx, state.ID.ValueString())
	if err != nil {
		if !njalla.IsNotFound(err) {
			resp.Diagnostics.AddError("Removing the server failed", err.Error())
		}
		return
	}
	if task == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, serverWait)
	defer cancel()
	if err := r.client.WaitTask(ctx, task, serverPoll); err != nil {
		resp.Diagnostics.AddError("Removing the server didn't finish",
			fmt.Sprintf("Njalla's task for removing server %s didn't finish: %s. Check the Njalla panel.", state.ID.ValueString(), err))
	}
}

// ImportState takes the server's id, as the Njalla panel and list-servers
// show it.
func (r *serverResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if strings.TrimSpace(req.ID) == "" {
		resp.Diagnostics.AddError("Invalid import id", "Expected the server's id at Njalla.")
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// setServer copies what Njalla reports into m: status, os_state, expiry and
// the addresses. A nil s leaves them empty.
func setServer(ctx context.Context, m *serverModel, s *njalla.Server) diag.Diagnostics {
	if s == nil {
		s = &njalla.Server{}
	}
	m.Status = types.StringValue(s.Status)
	m.OSState = types.StringValue(s.OSState)
	m.Expiry = types.StringValue(s.Expiry)
	m.IPv4, m.IPv6 = types.StringNull(), types.StringNull()
	for _, ip := range s.IPs {
		a, err := netip.ParseAddr(ip)
		switch {
		case err != nil:
		case a.Is4() && m.IPv4.IsNull():
			m.IPv4 = types.StringValue(ip)
		case !a.Is4() && m.IPv6.IsNull():
			m.IPv6 = types.StringValue(ip)
		}
	}
	ips := s.IPs
	if ips == nil {
		ips = []string{}
	}
	var diags diag.Diagnostics
	m.IPs, diags = types.ListValueFrom(ctx, types.StringType, ips)
	if m.SSHKey.IsUnknown() {
		m.SSHKey = types.StringValue(s.SSHKey)
		if s.SSHKey == "" {
			m.SSHKey = types.StringNull()
		}
	}
	if m.Autorenew.IsUnknown() {
		m.Autorenew = types.BoolValue(s.Autorenew)
	}
	if m.ReverseName.IsUnknown() {
		m.ReverseName = types.StringValue(s.ReverseName)
	}
	return diags
}

type knowable interface {
	IsNull() bool
	IsUnknown() bool
}

func known(v knowable) bool { return !v.IsNull() && !v.IsUnknown() }

// sameKey compares SSH keys without the whitespace around them, which
// heredocs and file() add.
func sameKey(a, b string) bool { return strings.TrimSpace(a) == strings.TrimSpace(b) }

// sameSSHKey keeps the state's key when the configured one only differs in
// the whitespace around it.
type sameSSHKey struct{}

func (sameSSHKey) Description(context.Context) string {
	return "Whitespace around the key is no change."
}

func (m sameSSHKey) MarkdownDescription(ctx context.Context) string { return m.Description(ctx) }

func (sameSSHKey) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if !req.StateValue.IsNull() && known(req.PlanValue) && sameKey(req.PlanValue.ValueString(), req.StateValue.ValueString()) {
		resp.PlanValue = req.StateValue
	}
}

// sshPublicKey refuses what is clearly not an OpenSSH public key, and above
// all a private key, which would otherwise be sent to Njalla and kept in
// plans and state.
type sshPublicKey struct{}

func (sshPublicKey) Description(context.Context) string {
	return "must be one SSH public key in OpenSSH format"
}

func (v sshPublicKey) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (v sshPublicKey) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	k := strings.TrimSpace(req.ConfigValue.ValueString())
	if strings.Contains(k, "PRIVATE KEY") {
		resp.Diagnostics.AddAttributeError(req.Path, "Private key in ssh_key",
			"ssh_key holds a private key. Use the public key (the .pub file) instead, and treat the private key as exposed: "+
				"it is now in this configuration.")
		return
	}
	f := strings.Fields(k)
	if len(f) < 2 || strings.Contains(k, "\n") || !(strings.HasPrefix(f[0], "ssh-") || strings.HasPrefix(f[0], "ecdsa-") || strings.HasPrefix(f[0], "sk-")) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid SSH key", "ssh_key "+v.Description(ctx)+", like `ssh-ed25519 AAAA... me@laptop`.")
	}
}
