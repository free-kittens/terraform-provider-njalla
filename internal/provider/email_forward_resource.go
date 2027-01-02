package provider

import (
	"context"
	"fmt"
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
	_ resource.ResourceWithConfigure   = (*emailForwardResource)(nil)
	_ resource.ResourceWithImportState = (*emailForwardResource)(nil)
)

// NewEmailForwardResource returns the njalla_email_forward resource.
func NewEmailForwardResource() resource.Resource { return &emailForwardResource{} }

type emailForwardResource struct{ client *njalla.Client }

type emailForwardModel struct {
	ID     types.String `tfsdk:"id"`
	Domain types.String `tfsdk:"domain"`
	From   types.String `tfsdk:"from"`
	To     types.String `tfsdk:"to"`
}

var (
	// localPartRE is a lower-case local part, or * for every address.
	// Njalla stores it as sent and removes it case-sensitively, so only one
	// spelling is allowed.
	localPartRE = regexp.MustCompile(`^(\*|[a-z0-9!#$%&'*+/=?^_{|}~-]+(\.[a-z0-9!#$%&'*+/=?^_{|}~-]+)*)$`)
	// emailRE is a full address. Njalla appends the domain to one without @.
	emailRE = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
)

const forwardingHelp = "Email forwards need mail forwarding to be on for the domain: set `mail_forwarding = true` in " +
	"njalla_domain_settings and add it to depends_on. Turning mail forwarding off deletes the domain's forwards."

func (r *emailForwardResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_email_forward"
}

func (r *emailForwardResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Forwards mail for one address of the domain, or all of them, to another address. " + forwardingHelp +
			" An address can have one forward.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "`<domain>/<from>`.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"domain": schema.StringAttribute{
				Required:      true,
				Description:   "The domain, for example `example.com`. Case and a trailing dot are ignored.",
				PlanModifiers: []planmodifier.String{sameHostname{}, stringplanmodifier.RequiresReplace()},
			},
			"from": schema.StringAttribute{
				Required: true,
				Description: "The address to forward, without the domain: `info` for `info@example.com`, or `*` for every " +
					"address that has no forward of its own. Lower case.",
				Validators: []validator.String{
					regexValidator{localPartRE, "must be a lower-case local part without @, like info, or *"},
				},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"to": schema.StringAttribute{
				Required:    true,
				Description: "The full address to forward to, for example `me@example.net`. Changing it edits the forward in place.",
				Validators:  []validator.String{regexValidator{emailRE, "must be a full email address, like me@example.net"}},
			},
		},
	}
}

func (r *emailForwardResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// Create refuses an address that already has a forward: add-forward would
// replace it without a word. It can be imported instead.
func (r *emailForwardResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan emailForwardModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	domain := normalizeHostname(plan.Domain.ValueString())
	from := plan.From.ValueString()
	existing, err := r.client.GetForward(ctx, domain, from)
	if njalla.IsPermissionDenied(err) {
		resp.Diagnostics.AddError("Njalla refused the email forward", sentence(err)+" "+forwardingHelp)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Listing email forwards failed", err.Error())
		return
	}
	if existing != nil {
		resp.Diagnostics.AddAttributeError(path.Root("from"), "Email forward already exists",
			fmt.Sprintf("%s already forwards to %s. Njalla would replace that, so import it instead: "+
				"`tofu import <address> %s/%s`.", existing.From, existing.To, domain, from))
		return
	}
	if _, err := r.client.AddForward(ctx, domain, from, plan.To.ValueString()); err != nil {
		resp.Diagnostics.AddError("Adding the email forward failed", err.Error())
		return
	}
	plan.ID = types.StringValue(domain + "/" + from)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *emailForwardResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state emailForwardModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	domain := normalizeHostname(state.Domain.ValueString())
	f, err := r.client.GetForward(ctx, domain, state.From.ValueString())
	if njalla.IsPermissionDenied(err) {
		// Mail forwarding was turned off, which deletes the forwards, or the
		// domain isn't in the account any more.
		if _, gerr := r.client.GetDomain(ctx, domain); gerr != nil {
			resp.Diagnostics.AddError("Reading the email forward failed", gerr.Error())
			return
		}
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading the email forward failed", err.Error())
		return
	}
	if f == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	state.To = types.StringValue(f.To)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// Update changes the target: adding a forward for the same address
// replaces it, with no moment without one.
func (r *emailForwardResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan emailForwardModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if _, err := r.client.AddForward(ctx, normalizeHostname(plan.Domain.ValueString()), plan.From.ValueString(), plan.To.ValueString()); err != nil {
		resp.Diagnostics.AddError("Changing the email forward failed", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

// Delete removes the forward and checks it's gone, since Njalla says
// nothing when the target didn't match.
func (r *emailForwardResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state emailForwardModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	domain := normalizeHostname(state.Domain.ValueString())
	from := state.From.ValueString()
	f, err := r.client.GetForward(ctx, domain, from)
	if njalla.IsPermissionDenied(err) || (err == nil && f == nil) {
		return // forwarding is off or the forward is gone: nothing to delete
	}
	if err != nil {
		resp.Diagnostics.AddError("Listing email forwards failed", err.Error())
		return
	}
	// Remove with the target Njalla has, which only an exact match removes.
	if err := r.client.RemoveForward(ctx, domain, from, f.To); err != nil {
		resp.Diagnostics.AddError("Removing the email forward failed", err.Error())
		return
	}
	if f, err := r.client.GetForward(ctx, domain, from); err == nil && f != nil {
		resp.Diagnostics.AddError("Email forward still exists", fmt.Sprintf("Njalla kept %s → %s after removing it.", f.From, f.To))
	}
}

// ImportState takes `<domain>/<from>`.
func (r *emailForwardResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	domain, from, ok := strings.Cut(req.ID, "/")
	if !ok || domain == "" || from == "" {
		resp.Diagnostics.AddError("Invalid import id", fmt.Sprintf("Expected <domain>/<from>, like example.com/info, got %q.", req.ID))
		return
	}
	domain = normalizeHostname(domain)
	from = strings.TrimSuffix(from, "@"+domain)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), domain+"/"+from)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("domain"), domain)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("from"), from)...)
}

// sentence ends an error's text with exactly one full stop, so more
// sentences can follow it.
func sentence(err error) string {
	return strings.TrimSuffix(err.Error(), ".") + "."
}
