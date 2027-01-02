package provider

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

var (
	_ resource.ResourceWithConfigure      = (*dnssecRecordResource)(nil)
	_ resource.ResourceWithImportState    = (*dnssecRecordResource)(nil)
	_ resource.ResourceWithValidateConfig = (*dnssecRecordResource)(nil)
)

// NewDNSSECRecordResource returns the njalla_dnssec_record resource.
func NewDNSSECRecordResource() resource.Resource { return &dnssecRecordResource{} }

type dnssecRecordResource struct{ client *njalla.Client }

type dnssecRecordModel struct {
	ID         types.String `tfsdk:"id"`
	Domain     types.String `tfsdk:"domain"`
	Algorithm  types.Int64  `tfsdk:"algorithm"`
	DigestType types.Int64  `tfsdk:"digest_type"`
	Digest     types.String `tfsdk:"digest"`
	KeyTag     types.Int64  `tfsdk:"key_tag"`
	PublicKey  types.String `tfsdk:"public_key"`
}

// The algorithms and digest types Njalla's panel offers.
var (
	dnssecAlgorithms  = []int64{5, 6, 7, 8, 10, 13, 14, 15, 16, 253, 254}
	dnssecDigestTypes = []int64{1, 2, 4}
	digestHexLen      = map[int64]int{1: 40, 2: 64, 4: 96}
	hexRE             = regexp.MustCompile(`^[0-9a-fA-F]+$`)
)

const customNSHelp = "Njalla only takes DNSSEC records for a domain with custom name servers that aren't Njalla's. " +
	"With Njalla's own name servers, turn on DNSSEC with njalla_domain_settings instead, and Njalla signs the domain itself."

func (r *dnssecRecordResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_dnssec_record"
}

func (r *dnssecRecordResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replaceInt := []planmodifier.Int64{int64planmodifier.RequiresReplace()}
	replaceStr := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		Description: "A DNSSEC record Njalla sends to the registry for a domain whose DNS is hosted elsewhere: a DS record, " +
			"or a public key on TLDs that take key data (`dnssec_type` in `njalla_domain`). " + customNSHelp + " " +
			"Going back to Njalla's name servers deletes the domain's DNSSEC records. Njalla can't edit a DNSSEC record, " +
			"so any change replaces it.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "Njalla's id for the record.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"domain": schema.StringAttribute{
				Required:      true,
				Description:   "The domain, for example `example.com`. Case and a trailing dot are ignored.",
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers: append([]planmodifier.String{sameHostname{}}, replaceStr...),
			},
			"algorithm": schema.Int64Attribute{
				Required:      true,
				Description:   "The key's DNSSEC algorithm number, for example `13` for ECDSA P-256 with SHA-256.",
				Validators:    []validator.Int64{int64validator.OneOf(dnssecAlgorithms...)},
				PlanModifiers: replaceInt,
			},
			"digest_type": schema.Int64Attribute{
				Optional:      true,
				Description:   "DS records: the digest type, `1` (SHA-1), `2` (SHA-256) or `4` (SHA-384).",
				Validators:    []validator.Int64{int64validator.OneOf(dnssecDigestTypes...)},
				PlanModifiers: replaceInt,
			},
			"digest": schema.StringAttribute{
				Optional:      true,
				Description:   "DS records: the digest in hex. Its length must match `digest_type`. Case is ignored.",
				Validators:    []validator.String{stringvalidator.RegexMatches(hexRE, "must be hexadecimal")},
				PlanModifiers: append([]planmodifier.String{caseInsensitive{}}, replaceStr...),
			},
			"key_tag": schema.Int64Attribute{
				Optional:      true,
				Description:   "DS records: the key tag of the key the digest is of.",
				Validators:    []validator.Int64{int64validator.Between(1, 65535)},
				PlanModifiers: replaceInt,
			},
			"public_key": schema.StringAttribute{
				Optional:      true,
				Description:   "Key data TLDs only: the public key, in base64, instead of a digest.",
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers: replaceStr,
			},
		},
	}
}

func (r *dnssecRecordResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// ValidateConfig catches what Njalla would drop without an error: a DS
// record without all its fields, or a digest of the wrong length.
func (r *dnssecRecordResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m dnssecRecordModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !m.PublicKey.IsNull() {
		for name, v := range map[string]bool{"digest": !m.Digest.IsNull(), "digest_type": !m.DigestType.IsNull(), "key_tag": !m.KeyTag.IsNull()} {
			if v {
				resp.Diagnostics.AddAttributeError(path.Root(name), "Digest and public key together",
					"Set either public_key, or digest, digest_type and key_tag.")
			}
		}
		return
	}
	for name, v := range map[string]bool{"digest": m.Digest.IsNull(), "digest_type": m.DigestType.IsNull(), "key_tag": m.KeyTag.IsNull()} {
		if v {
			resp.Diagnostics.AddAttributeError(path.Root(name), "Missing DS field",
				"A DS record needs digest, digest_type and key_tag. On TLDs that take key data, set public_key instead.")
		}
	}
	if m.Digest.IsUnknown() || m.DigestType.IsUnknown() || m.Digest.IsNull() || m.DigestType.IsNull() {
		return
	}
	if want := digestHexLen[m.DigestType.ValueInt64()]; want != 0 && len(m.Digest.ValueString()) != want {
		resp.Diagnostics.AddAttributeError(path.Root("digest"), "Wrong digest length",
			fmt.Sprintf("Digest type %d needs %d hex characters, got %d. Njalla would drop the record without an error.",
				m.DigestType.ValueInt64(), want, len(m.Digest.ValueString())))
	}
}

func (m dnssecRecordModel) toAPI() njalla.DNSSECRecord {
	return njalla.DNSSECRecord{
		Algorithm:  m.Algorithm.ValueInt64(),
		DigestType: m.DigestType.ValueInt64(),
		Digest:     strings.ToLower(m.Digest.ValueString()),
		KeyTag:     m.KeyTag.ValueInt64(),
		PublicKey:  m.PublicKey.ValueString(),
	}
}

func (r *dnssecRecordResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan dnssecRecordModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	domain := normalizeHostname(plan.Domain.ValueString())
	rec, err := r.client.AddDNSSEC(ctx, domain, plan.toAPI())
	switch {
	case njalla.IsPermissionDenied(err):
		resp.Diagnostics.AddError("Njalla refused the DNSSEC record", sentence(err)+" "+customNSHelp)
		return
	case errors.Is(err, njalla.ErrDNSSECNotStored):
		resp.Diagnostics.AddError("Njalla didn't store the DNSSEC record", sentence(err)+
			" Check that the record matches the TLD's dnssec_type in njalla_domain: dsData takes a digest, keyData a public key.")
		return
	case err != nil:
		resp.Diagnostics.AddError("Adding the DNSSEC record failed", err.Error())
		return
	}
	plan.ID = types.StringValue(rec.ID)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *dnssecRecordResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state dnssecRecordModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	domain := normalizeHostname(state.Domain.ValueString())
	list, err := r.client.ListDNSSEC(ctx, domain)
	if njalla.IsPermissionDenied(err) {
		// Either the domain went back to Njalla's name servers, which
		// deletes its DNSSEC records, or it isn't in the account any more.
		if _, gerr := r.client.GetDomain(ctx, domain); gerr != nil {
			resp.Diagnostics.AddError("Reading the DNSSEC record failed", gerr.Error())
			return
		}
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading the DNSSEC record failed", err.Error())
		return
	}
	for _, rec := range list {
		if rec.ID != state.ID.ValueString() {
			continue
		}
		state.Algorithm = types.Int64Value(rec.Algorithm)
		state.DigestType = optInt64(rec.DigestType)
		state.KeyTag = optInt64(rec.KeyTag)
		if !strings.EqualFold(state.Digest.ValueString(), rec.Digest) {
			state.Digest = optString(rec.Digest)
		}
		state.PublicKey = optString(rec.PublicKey)
		resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
		return
	}
	resp.State.RemoveResource(ctx)
}

// Update is never called: every attribute replaces the record.
func (r *dnssecRecordResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError("DNSSEC records can't be edited", "Njalla has no method to edit a DNSSEC record; it should have been replaced.")
}

func (r *dnssecRecordResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state dnssecRecordModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.RemoveDNSSEC(ctx, normalizeHostname(state.Domain.ValueString()), state.ID.ValueString())
	if err != nil && !njalla.IsPermissionDenied(err) { // denied: back on Njalla's name servers, already deleted
		resp.Diagnostics.AddError("Removing the DNSSEC record failed", err.Error())
	}
}

// ImportState takes `<domain>/<id>`.
func (r *dnssecRecordResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	domain, id, ok := strings.Cut(req.ID, "/")
	if !ok || domain == "" || id == "" {
		resp.Diagnostics.AddError("Invalid import id", fmt.Sprintf("Expected <domain>/<id>, got %q. The ids are in list-dnssec or the Njalla panel.", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("domain"), normalizeHostname(domain))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
}

// optInt64 turns 0, which the API leaves out, into null.
func optInt64(v int64) types.Int64 {
	if v == 0 {
		return types.Int64Null()
	}
	return types.Int64Value(v)
}

// caseInsensitive keeps the state's value when the configured one only
// differs in case, so a digest in upper case isn't shown as a change.
type caseInsensitive struct{}

func (caseInsensitive) Description(context.Context) string { return "Case is ignored." }

func (m caseInsensitive) MarkdownDescription(ctx context.Context) string { return m.Description(ctx) }

func (caseInsensitive) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.StateValue.IsNull() || req.PlanValue.IsNull() || req.PlanValue.IsUnknown() {
		return
	}
	if strings.EqualFold(req.StateValue.ValueString(), req.PlanValue.ValueString()) {
		resp.PlanValue = req.StateValue
	}
}
