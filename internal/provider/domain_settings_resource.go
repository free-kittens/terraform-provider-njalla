package provider

import (
	"context"
	"fmt"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

var (
	_ resource.ResourceWithConfigure   = (*domainSettingsResource)(nil)
	_ resource.ResourceWithImportState = (*domainSettingsResource)(nil)
	_ resource.ResourceWithModifyPlan  = (*domainSettingsResource)(nil)
)

// NewDomainSettingsResource returns the njalla_domain_settings resource.
func NewDomainSettingsResource() resource.Resource { return &domainSettingsResource{} }

type domainSettingsResource struct{ client *njalla.Client }

type domainSettingsModel struct {
	ID             types.String `tfsdk:"id"`
	Domain         types.String `tfsdk:"domain"`
	MailForwarding types.Bool   `tfsdk:"mail_forwarding"`
	DNSSEC         types.Bool   `tfsdk:"dnssec"`
	Locked         types.Bool   `tfsdk:"locked"`
	Nameservers    types.List   `tfsdk:"nameservers"`
}

func (r *domainSettingsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domain_settings"
}

func (r *domainSettingsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keep := []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		Description: "Settings of a domain you already own at Njalla. Only the settings you set are managed; " +
			"the others are read and left alone. Destroying this resource changes nothing at Njalla: " +
			"the domain keeps its settings and is only removed from the state.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "The domain.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"domain": schema.StringAttribute{
				Required:      true,
				Description:   "The domain, for example `example.com`. It must already be in your account.",
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"mail_forwarding": schema.BoolAttribute{
				Optional: true, Computed: true, PlanModifiers: keep,
				Description: "Njalla's email forwarding. **Turning it on replaces the domain's MX records on `@` and its " +
					"A record on `mail` with Njalla's own**, and turning it off removes those again, leaving no MX record.",
			},
			"dnssec": schema.BoolAttribute{
				Optional: true, Computed: true, PlanModifiers: keep,
				Description: "Whether Njalla signs the domain with DNSSEC.",
			},
			"locked": schema.BoolAttribute{
				Optional: true, Computed: true, PlanModifiers: keep,
				Description: "Whether the domain is locked against transfers. Not every TLD supports a lock.",
			},
			"nameservers": schema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Custom name servers, or an empty list for Njalla's own. Case and a trailing dot are ignored. Njalla's API doesn't return the " +
					"name servers, so changes made outside OpenTofu are not detected: the state keeps what was last set. " +
					"Leave it out to not manage them at all.",
				Validators: []validator.List{
					listvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1)),
					listvalidator.UniqueValues(),
				},
				PlanModifiers: []planmodifier.List{sameHostnames{}},
			},
		},
	}
}

func (r *domainSettingsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// ModifyPlan warns before mail forwarding is turned on, since that deletes
// the domain's own MX records.
func (r *domainSettingsResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var plan domainSettingsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || !plan.MailForwarding.ValueBool() {
		return
	}
	if !req.State.Raw.IsNull() {
		var state domainSettingsModel
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		if state.MailForwarding.ValueBool() {
			return
		}
	}
	resp.Diagnostics.AddAttributeWarning(path.Root("mail_forwarding"), "Mail forwarding replaces MX records",
		fmt.Sprintf("If mail forwarding is off for %s now, turning it on deletes the domain's MX records on @ and its "+
			"A record on mail, and adds Njalla's own. njalla_record resources for those records will be recreated "+
			"on the next apply, next to Njalla's.", plan.Domain.ValueString()))
}

func (r *domainSettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan domainSettingsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ch, diags := changes(ctx, plan, nil)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	dom, err := r.apply(ctx, plan.Domain.ValueString(), ch)
	if err != nil {
		resp.Diagnostics.AddError("Changing Njalla domain settings failed", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, settingsFromAPI(plan, dom))...)
}

func (r *domainSettingsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state domainSettingsModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	dom, err := r.client.GetDomain(ctx, normalizeHostname(state.Domain.ValueString()))
	if err != nil {
		resp.Diagnostics.AddError("Reading Njalla domain failed", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, settingsFromAPI(state, dom))...)
}

func (r *domainSettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state domainSettingsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ch, diags := changes(ctx, plan, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	dom, err := r.apply(ctx, plan.Domain.ValueString(), ch)
	if err != nil {
		resp.Diagnostics.AddError("Changing Njalla domain settings failed", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, settingsFromAPI(plan, dom))...)
}

// Delete leaves the domain as it is: putting settings back could take a
// live domain offline or break DNSSEC validation.
func (r *domainSettingsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state domainSettingsModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.AddWarning("Domain settings left as they are",
		fmt.Sprintf("%s keeps its current settings at Njalla. It was only removed from the state.", state.Domain.ValueString()))
}

func (r *domainSettingsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("domain"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), normalizeHostname(req.ID))...)
}

// apply sends the changes, or only reads the domain when there are none.
func (r *domainSettingsResource) apply(ctx context.Context, domain string, ch njalla.DomainChanges) (njalla.Domain, error) {
	domain = normalizeHostname(domain)
	if ch == (njalla.DomainChanges{}) {
		return r.client.GetDomain(ctx, domain)
	}
	return r.client.EditDomain(ctx, domain, ch)
}

// changes returns the settings to send: those set in the plan that differ
// from the state. With no state (create) every set value is sent.
func changes(ctx context.Context, plan domainSettingsModel, state *domainSettingsModel) (njalla.DomainChanges, diag.Diagnostics) {
	var ch njalla.DomainChanges
	pick := func(p types.Bool, s func(*domainSettingsModel) types.Bool) *bool {
		if p.IsNull() || p.IsUnknown() {
			return nil
		}
		if state != nil && s(state).Equal(p) {
			return nil
		}
		v := p.ValueBool()
		return &v
	}
	ch.MailForwarding = pick(plan.MailForwarding, func(m *domainSettingsModel) types.Bool { return m.MailForwarding })
	ch.DNSSEC = pick(plan.DNSSEC, func(m *domainSettingsModel) types.Bool { return m.DNSSEC })
	ch.Lock = pick(plan.Locked, func(m *domainSettingsModel) types.Bool { return m.Locked })

	if plan.Nameservers.IsNull() || plan.Nameservers.IsUnknown() {
		return ch, nil
	}
	var ns []string
	diags := plan.Nameservers.ElementsAs(ctx, &ns, false)
	if diags.HasError() {
		return ch, diags
	}
	for i := range ns {
		ns[i] = normalizeHostname(ns[i])
	}
	if state != nil && !state.Nameservers.IsNull() {
		var prior []string
		diags.Append(state.Nameservers.ElementsAs(ctx, &prior, false)...)
		for i := range prior {
			prior[i] = normalizeHostname(prior[i])
		}
		if slices.Equal(ns, prior) {
			return ch, diags
		}
	}
	ch.Nameservers = &ns
	return ch, diags
}

// settingsFromAPI fills the state from what Njalla returned. Name servers
// can't be read, so they keep the value from the plan or state.
func settingsFromAPI(m domainSettingsModel, d njalla.Domain) domainSettingsModel {
	m.ID = types.StringValue(d.Name)
	m.MailForwarding = boolFromAPI(m.MailForwarding, d.MailForwarding)
	m.DNSSEC = boolFromAPI(m.DNSSEC, d.DNSSECEnabled)
	m.Locked = boolFromAPI(m.Locked, d.Locked)
	if m.Nameservers.IsUnknown() {
		m.Nameservers = types.ListNull(types.StringType)
	}
	return m
}

// boolFromAPI takes Njalla's value. When Njalla leaves a setting out, as it
// does for locked on some TLDs, a value that was set keeps it instead of
// turning null.
func boolFromAPI(prior types.Bool, v *bool) types.Bool {
	if v == nil && !prior.IsUnknown() {
		return prior
	}
	return types.BoolPointerValue(v)
}

// sameHostnames keeps the state's name servers when the configured ones only
// differ in case or a trailing dot, so that isn't shown as a change.
type sameHostnames struct{}

func (sameHostnames) Description(context.Context) string {
	return "Name servers that differ only in case or a trailing dot are the same."
}

func (m sameHostnames) MarkdownDescription(ctx context.Context) string { return m.Description(ctx) }

func (sameHostnames) PlanModifyList(ctx context.Context, req planmodifier.ListRequest, resp *planmodifier.ListResponse) {
	if req.StateValue.IsNull() || req.PlanValue.IsNull() || req.PlanValue.IsUnknown() {
		return
	}
	var planned, prior []string
	resp.Diagnostics.Append(req.PlanValue.ElementsAs(ctx, &planned, false)...)
	resp.Diagnostics.Append(req.StateValue.ElementsAs(ctx, &prior, false)...)
	if resp.Diagnostics.HasError() || len(planned) != len(prior) {
		return
	}
	for i := range planned {
		if normalizeHostname(planned[i]) != normalizeHostname(prior[i]) {
			return
		}
	}
	resp.PlanValue = req.StateValue
}
