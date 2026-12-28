package provider

import (
	"context"
	"encoding/base64"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

var (
	_ resource.ResourceWithConfigure   = (*vpnResource)(nil)
	_ resource.ResourceWithImportState = (*vpnResource)(nil)
	_ resource.ResourceWithModifyPlan  = (*vpnResource)(nil)
)

// NewVPNResource returns the njalla_vpn resource.
func NewVPNResource() resource.Resource { return &vpnResource{} }

type vpnResource struct{ client *njalla.Client }

type vpnModel struct {
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	Autorenew       types.Bool   `tfsdk:"autorenew"`
	PublicKey       types.String `tfsdk:"public_key"`
	Expiry          types.String `tfsdk:"expiry"`
	Status          types.String `tfsdk:"status"`
	WireGuardConfig types.String `tfsdk:"wireguard_config"`
}

func (r *vpnResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vpn"
}

func (r *vpnResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A Njalla VPN client using WireGuard. **Creating one buys it from your Njalla wallet.** " +
			"The provider never renews a VPN: that's `autorenew`, or the Njalla panel.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "The VPN's id at Njalla.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "A name for the VPN. Changing it edits the VPN in place.",
			},
			"autorenew": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "Whether Njalla renews the VPN from your wallet when it runs out. Defaults to `false`.",
			},
			"public_key": schema.StringAttribute{
				Optional: true,
				Description: "Your WireGuard public key, from `wg pubkey`. Never put the private key here. With it set, " +
					"your private key never leaves your device, and `wireguard_config` has a placeholder where it goes. " +
					"Without it, Njalla generates the keys, and `wireguard_config` holds the private key. " +
					"Removing it has Njalla generate new keys, so existing clients stop working.",
				Validators: []validator.String{wireGuardKeyValidator{}},
			},
			"expiry": schema.StringAttribute{
				Computed:      true,
				Description:   "When the VPN runs out, as Njalla gives it, for example `2027-01-28`.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"status": schema.StringAttribute{
				Computed:      true,
				Description:   "The VPN's status at Njalla, for example `active`.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"wireguard_config": schema.StringAttribute{
				Computed:  true,
				Sensitive: true,
				Description: "The WireGuard client configuration for `wg-quick`. Without `public_key` it holds the " +
					"private key, and like every attribute it is stored in the state: keep the state private, or set `public_key`. " +
					"With `public_key`, put your private key in its `PrivateKey` line yourself.",
			},
		},
	}
}

func (r *vpnResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// ModifyPlan warns before a VPN is bought or deleted.
func (r *vpnResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	switch {
	case req.State.Raw.IsNull() && !req.Plan.Raw.IsNull():
		resp.Diagnostics.AddWarning("Creating a VPN costs money",
			"Applying this plan buys a new VPN from your Njalla wallet.")
	case !req.State.Raw.IsNull() && req.Plan.Raw.IsNull():
		var state vpnModel
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		resp.Diagnostics.AddWarning("Destroying a VPN deletes it",
			fmt.Sprintf("Applying this plan deletes the VPN %q at Njalla. Clients using its configuration stop working.",
				state.Name.ValueString()))
	}
}

func (r *vpnResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan vpnModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, err := r.client.AddVPN(ctx, plan.Name.ValueString(), plan.Autorenew.ValueBool())
	if err != nil {
		resp.Diagnostics.AddError("Adding the VPN failed", err.Error())
		return
	}
	// Save the id first: the VPN is paid for, and a failure below must not
	// leave it out of the state, where the next apply would buy another.
	plan.ID = types.StringValue(id)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
	if !plan.PublicKey.IsNull() {
		key := plan.PublicKey.ValueString()
		if err := r.client.EditVPN(ctx, id, njalla.VPNChanges{PublicKey: &key}); err != nil {
			resp.Diagnostics.AddError("Setting the VPN's public key failed",
				fmt.Sprintf("The VPN %s was bought and is in the state; the next apply sets the key again. %s", id, err))
			resp.Diagnostics.Append(resp.State.Set(ctx, r.fromAPI(plan, &njalla.VPN{ID: id, Name: plan.Name.ValueString(),
				Autorenew: plan.Autorenew.ValueBool()}, true))...)
			return
		}
	}
	v, err := r.client.GetVPN(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Reading the new VPN failed", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, r.fromAPI(plan, v, false))...)
}

// fromAPI fills the state from Njalla's answer. keyPending leaves
// public_key null, so the next plan sets it again.
func (r *vpnResource) fromAPI(prior vpnModel, v *njalla.VPN, keyPending bool) vpnModel {
	m := vpnModel{
		ID:              types.StringValue(v.ID),
		Name:            types.StringValue(v.Name),
		Autorenew:       types.BoolValue(v.Autorenew),
		PublicKey:       prior.PublicKey,
		Expiry:          optString(v.Expiry),
		Status:          optString(v.Status),
		WireGuardConfig: optString(v.WireGuard),
	}
	if keyPending {
		m.PublicKey = types.StringNull()
	}
	return m
}

func (r *vpnResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state vpnModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.client.GetVPN(ctx, state.ID.ValueString())
	if err != nil {
		gone, lerr := r.gone(ctx, state.ID.ValueString(), err)
		if lerr != nil {
			resp.Diagnostics.AddError("Reading the VPN failed", lerr.Error())
			return
		}
		if gone {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Reading the VPN failed", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, r.fromAPI(state, v, false))...)
}

// gone reports whether a VPN that get-vpn refused is really gone: a 404, or
// a 403 for a VPN list-vpns no longer has. Njalla's answer for a deleted
// VPN isn't documented.
func (r *vpnResource) gone(ctx context.Context, id string, err error) (bool, error) {
	if !njalla.IsNotFound(err) && !njalla.IsPermissionDenied(err) {
		return false, nil
	}
	list, lerr := r.client.ListVPNs(ctx)
	if lerr != nil {
		return false, lerr
	}
	for _, v := range list {
		if v.ID == id {
			return false, nil
		}
	}
	return true, nil
}

func (r *vpnResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state vpnModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var ch njalla.VPNChanges
	if !plan.Name.Equal(state.Name) {
		n := plan.Name.ValueString()
		ch.Name = &n
	}
	if !plan.Autorenew.Equal(state.Autorenew) {
		a := plan.Autorenew.ValueBool()
		ch.Autorenew = &a
	}
	if !plan.PublicKey.Equal(state.PublicKey) {
		k := plan.PublicKey.ValueString() // "" for null: Njalla generates new keys
		ch.PublicKey = &k
	}
	id := state.ID.ValueString()
	if ch != (njalla.VPNChanges{}) {
		if err := r.client.EditVPN(ctx, id, ch); err != nil {
			resp.Diagnostics.AddError("Changing the VPN failed", err.Error())
			return
		}
	}
	v, err := r.client.GetVPN(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Reading the VPN failed", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, r.fromAPI(plan, v, false))...)
}

func (r *vpnResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state vpnModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := state.ID.ValueString()
	if err := r.client.RemoveVPN(ctx, id); err != nil {
		if gone, _ := r.gone(ctx, id, err); gone {
			return
		}
		resp.Diagnostics.AddError("Removing the VPN failed", err.Error())
	}
}

// ImportState takes the VPN's id, from the Njalla panel or list-vpns.
func (r *vpnResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// wireGuardKeyValidator checks a value is a WireGuard key: 32 bytes in
// base64, which is 44 characters ending in "=".
type wireGuardKeyValidator struct{}

func (wireGuardKeyValidator) Description(context.Context) string {
	return "must be a WireGuard public key: 44 characters of base64, as `wg pubkey` prints it"
}

func (v wireGuardKeyValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v wireGuardKeyValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	b, err := base64.StdEncoding.DecodeString(req.ConfigValue.ValueString())
	if err != nil || len(b) != 32 {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid WireGuard key", v.Description(ctx)+".")
	}
}
