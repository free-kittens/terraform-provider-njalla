package provider

import (
	"context"
	"fmt"
	"net/netip"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

var (
	_ resource.ResourceWithConfigure      = (*glueRecordResource)(nil)
	_ resource.ResourceWithImportState    = (*glueRecordResource)(nil)
	_ resource.ResourceWithValidateConfig = (*glueRecordResource)(nil)
	_ resource.ResourceWithUpgradeState   = (*glueRecordResource)(nil)
)

// NewGlueRecordResource returns the njalla_glue_record resource.
func NewGlueRecordResource() resource.Resource { return &glueRecordResource{} }

type glueRecordResource struct{ client *njalla.Client }

type glueRecordModel struct {
	ID     types.String `tfsdk:"id"`
	Domain types.String `tfsdk:"domain"`
	Name   types.String `tfsdk:"name"`
	IPv4   types.String `tfsdk:"ipv4_address"`
	IPv6   types.String `tfsdk:"ipv6_address"`
}

// glueNameRE is one or more lower-case host name labels. Njalla stores the
// name exactly as sent, so the provider only sends this form.
var glueNameRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)

func (r *glueRecordResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_glue_record"
}

func (r *glueRecordResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Version: 1,
		Description: "A glue record: the addresses the registry publishes for a name server inside the domain, such as " +
			"`ns1.example.com` when `example.com` uses it as a name server. Njalla doesn't create DNS records for glue, " +
			"so add an `njalla_record` too if the name should resolve in your own zone.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "`<domain>/<name>`.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"domain": schema.StringAttribute{
				Required:      true,
				Description:   "The domain, for example `example.com`. Case and a trailing dot are ignored.",
				PlanModifiers: []planmodifier.String{sameHostname{}, stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required: true,
				Description: "The name server's name inside the domain, without the domain: `ns1` for `ns1.example.com`. " +
					"Lower case, without a trailing dot.",
				Validators: []validator.String{
					regexValidator{glueNameRE, "must be lower-case host name labels without the domain or a trailing dot, like ns1"},
				},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"ipv4_address": schema.StringAttribute{
				Optional:      true,
				Description:   "The name server's IPv4 address. Set this, `ipv6_address`, or both.",
				Validators:    []validator.String{ipValidator{v4: true}},
				PlanModifiers: []planmodifier.String{sameIP{}},
			},
			"ipv6_address": schema.StringAttribute{
				Optional:      true,
				Description:   "The name server's IPv6 address. Set this, `ipv4_address`, or both.",
				Validators:    []validator.String{ipValidator{v4: false}},
				PlanModifiers: []planmodifier.String{sameIP{}},
			},
		},
	}
}

// UpgradeState reads state written by v0.5.0 and earlier, which had
// address4 and address6.
func (r *glueRecordResource) UpgradeState(context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		0: renameAttributes(map[string]string{"address4": "ipv4_address", "address6": "ipv6_address"}),
	}
}

func (r *glueRecordResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *glueRecordResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m glueRecordModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if m.IPv4.IsNull() && m.IPv6.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("ipv4_address"), "No address", "A glue record needs ipv4_address, ipv6_address, or both.")
	}
	if m.Name.IsUnknown() || m.Domain.IsUnknown() {
		return
	}
	domain := normalizeHostname(m.Domain.ValueString())
	if n := m.Name.ValueString(); domain != "" && (n == domain || strings.HasSuffix(n, "."+domain)) {
		resp.Diagnostics.AddAttributeError(path.Root("name"), "Name includes the domain",
			fmt.Sprintf("Set name without the domain: %q, not %q.", strings.TrimSuffix(strings.TrimSuffix(n, domain), "."), n))
	}
}

func (m glueRecordModel) toAPI() njalla.Glue {
	return njalla.Glue{Name: m.Name.ValueString(), Address4: m.IPv4.ValueString(), Address6: m.IPv6.ValueString()}
}

// Create refuses a name that already has glue: add-glue would overwrite it
// without a word. Existing glue can be imported instead.
func (r *glueRecordResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan glueRecordModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	domain := normalizeHostname(plan.Domain.ValueString())
	name := plan.Name.ValueString()
	existing, err := r.client.GetGlue(ctx, domain, name)
	if err != nil {
		resp.Diagnostics.AddError("Listing glue records failed", err.Error())
		return
	}
	if existing != nil {
		resp.Diagnostics.AddAttributeError(path.Root("name"), "Glue record already exists",
			fmt.Sprintf("%s already has a glue record for %s. Njalla would overwrite it, so import it instead: "+
				"`tofu import <address> %s/%s`.", domain, name, domain, name))
		return
	}
	if err := r.client.AddGlue(ctx, domain, plan.toAPI()); err != nil {
		resp.Diagnostics.AddError("Adding the glue record failed", err.Error())
		return
	}
	plan.ID = types.StringValue(domain + "/" + name)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *glueRecordResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state glueRecordModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	g, err := r.client.GetGlue(ctx, normalizeHostname(state.Domain.ValueString()), state.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Reading the glue record failed", err.Error())
		return
	}
	if g == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	state.IPv4 = keepSameIP(state.IPv4, g.Address4)
	state.IPv6 = keepSameIP(state.IPv6, g.Address6)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// Update sends both addresses: edit-glue replaces both, so an address
// removed from the configuration is removed at Njalla.
func (r *glueRecordResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan glueRecordModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.EditGlue(ctx, normalizeHostname(plan.Domain.ValueString()), plan.toAPI()); err != nil {
		resp.Diagnostics.AddError("Changing the glue record failed", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *glueRecordResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state glueRecordModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.RemoveGlue(ctx, normalizeHostname(state.Domain.ValueString()), state.Name.ValueString())
	if err != nil && !njalla.IsNotFound(err) {
		resp.Diagnostics.AddError("Removing the glue record failed", err.Error())
	}
}

// ImportState takes `<domain>/<name>`.
func (r *glueRecordResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	domain, name, ok := strings.Cut(req.ID, "/")
	if !ok || domain == "" || name == "" {
		resp.Diagnostics.AddError("Invalid import id", fmt.Sprintf("Expected <domain>/<name>, like example.com/ns1, got %q.", req.ID))
		return
	}
	domain = normalizeHostname(domain)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), domain+"/"+name)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("domain"), domain)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), name)...)
}

// keepSameIP keeps the configured spelling of an address when Njalla's is
// the same address written differently, such as 2001:DB8::1.
func keepSameIP(prior types.String, remote string) types.String {
	if remote == "" {
		return types.StringNull()
	}
	a, err1 := netip.ParseAddr(prior.ValueString())
	b, err2 := netip.ParseAddr(remote)
	if err1 == nil && err2 == nil && a == b {
		return prior
	}
	return types.StringValue(remote)
}

// sameIP keeps the state's address when the configured one is the same
// address written differently.
type sameIP struct{}

func (sameIP) Description(context.Context) string {
	return "The same address written differently is no change."
}

func (m sameIP) MarkdownDescription(ctx context.Context) string { return m.Description(ctx) }

func (sameIP) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.StateValue.IsNull() || req.PlanValue.IsNull() || req.PlanValue.IsUnknown() {
		return
	}
	if keepSameIP(req.PlanValue, req.StateValue.ValueString()).Equal(req.PlanValue) {
		resp.PlanValue = req.StateValue
	}
}

// ipValidator checks that a value is an IPv4 or an IPv6 address.
type ipValidator struct{ v4 bool }

func (v ipValidator) Description(context.Context) string {
	if v.v4 {
		return "must be an IPv4 address"
	}
	return "must be an IPv6 address"
}

func (v ipValidator) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (v ipValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	a, err := netip.ParseAddr(req.ConfigValue.ValueString())
	if err != nil || a.Is4() != v.v4 || a.Zone() != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid address", fmt.Sprintf("%q %s.", req.ConfigValue.ValueString(), v.Description(ctx)))
	}
}

// regexValidator is stringvalidator.RegexMatches with a plain message.
type regexValidator struct {
	re  *regexp.Regexp
	msg string
}

func (v regexValidator) Description(context.Context) string { return v.msg }

func (v regexValidator) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (v regexValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if !v.re.MatchString(req.ConfigValue.ValueString()) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid name", fmt.Sprintf("%q %s.", req.ConfigValue.ValueString(), v.msg))
	}
}
