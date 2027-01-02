package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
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
	_ resource.ResourceWithConfigure    = (*apiTokenResource)(nil)
	_ resource.ResourceWithImportState  = (*apiTokenResource)(nil)
	_ resource.ResourceWithModifyPlan   = (*apiTokenResource)(nil)
	_ resource.ResourceWithUpgradeState = (*apiTokenResource)(nil)
)

// NewAPITokenResource returns the njalla_api_token resource.
func NewAPITokenResource() resource.Resource { return &apiTokenResource{} }

type apiTokenResource struct{ client *njalla.Client }

type apiTokenModel struct {
	ID       types.String `tfsdk:"id"`
	Name     types.String `tfsdk:"name"`
	IPs      types.Set    `tfsdk:"allowed_ips"`
	Domains  types.Set    `tfsdk:"allowed_domains"`
	Servers  types.Set    `tfsdk:"allowed_servers"`
	Methods  types.Set    `tfsdk:"allowed_methods"`
	Prefixes types.Set    `tfsdk:"allowed_prefixes"`
	Types    types.Set    `tfsdk:"allowed_types"`
	Key      types.String `tfsdk:"key"`
	Created  types.String `tfsdk:"created"`
}

// tokenLimit is one of the token's limits: its attribute, what it limits,
// and where it lives in the model and in Njalla's token.
type tokenLimit struct {
	attr, what string
	model      func(*apiTokenModel) *types.Set
	api        func(*njalla.Token) []string
	limits     func(*njalla.TokenLimits) *[]string
}

var tokenLimits = []tokenLimit{
	{"allowed_ips", "IP addresses", func(m *apiTokenModel) *types.Set { return &m.IPs },
		func(t *njalla.Token) []string { return t.From }, func(l *njalla.TokenLimits) *[]string { return &l.From }},
	{"allowed_domains", "domains", func(m *apiTokenModel) *types.Set { return &m.Domains },
		func(t *njalla.Token) []string { return t.Domains }, func(l *njalla.TokenLimits) *[]string { return &l.Domains }},
	{"allowed_servers", "servers", func(m *apiTokenModel) *types.Set { return &m.Servers },
		func(t *njalla.Token) []string { return t.Servers }, func(l *njalla.TokenLimits) *[]string { return &l.Servers }},
	{"allowed_methods", "API methods", func(m *apiTokenModel) *types.Set { return &m.Methods },
		func(t *njalla.Token) []string { return t.Methods }, func(l *njalla.TokenLimits) *[]string { return &l.Methods }},
	{"allowed_prefixes", "record name prefixes", func(m *apiTokenModel) *types.Set { return &m.Prefixes },
		func(t *njalla.Token) []string { return t.Prefixes }, func(l *njalla.TokenLimits) *[]string { return &l.Prefixes }},
	{"allowed_types", "record types", func(m *apiTokenModel) *types.Set { return &m.Types },
		func(t *njalla.Token) []string { return t.Types }, func(l *njalla.TokenLimits) *[]string { return &l.Types }},
}

func (r *apiTokenResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_api_token"
}

func limitAttr(desc string, extra ...validator.Set) schema.SetAttribute {
	return schema.SetAttribute{
		Optional:    true,
		ElementType: types.StringType,
		Description: desc + " Leave it out for no limit. An empty set is refused, because Njalla treats it as no limit.",
		Validators:  append([]validator.Set{setvalidator.SizeAtLeast(1)}, extra...),
	}
}

func (r *apiTokenResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Version: 1,
		Description: "A Njalla API token, limited to what it needs, for example a token for ACME DNS challenges. " +
			"The token's `key` is stored in the state: keep the state private.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "A hash of the key, so the key itself never shows in plans or logs.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "A name for the token, shown in the Njalla panel. Njalla's API calls it the comment. Import finds the token by it, so keep it unique.",
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"allowed_ips": limitAttr("The IP addresses or networks the token may be used from, such as `203.0.113.7` or `2001:db8::/32`.",
				setvalidator.ValueStringsAre(ipOrPrefixValidator{})),
			"allowed_domains": limitAttr("The domains the token may use. They must be in your account.",
				setvalidator.ValueStringsAre(stringvalidator.RegexMatches(domainRE, "must be a lower-case domain name without a trailing dot"))),
			"allowed_servers": limitAttr("The ids of the servers the token may use. They must be in your account."),
			"allowed_methods": limitAttr("The API methods the token may call, such as `list-records`.",
				setvalidator.ValueStringsAre(stringvalidator.OneOf(njalla.Methods...))),
			"allowed_prefixes": limitAttr("The DNS record name prefixes the token may add, change or remove, such as `_acme-challenge`."),
			"allowed_types":    limitAttr("The DNS record types the token may add, change or remove, such as `TXT`."),
			"key": schema.StringAttribute{
				Computed:      true,
				Sensitive:     true,
				Description:   "The token itself. Treat it like a password.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"created": schema.StringAttribute{
				Computed:      true,
				Description:   "When the token was created, as Njalla gives it.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

var domainRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// UpgradeState reads state written by v0.5.0 and earlier, which had comment
// and from.
func (r *apiTokenResource) UpgradeState(context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		0: renameAttributes(map[string]string{"comment": "name", "from": "allowed_ips"}),
	}
}

func (r *apiTokenResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// ModifyPlan warns when a token gets wider powers than it had.
func (r *apiTokenResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var plan apiTokenModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	methods := setStrings(plan.Methods)
	if plan.Methods.IsNull() {
		resp.Diagnostics.AddAttributeWarning(path.Root("allowed_methods"), "The token may call every API method",
			"Without allowed_methods, the token can do anything your account can within its other limits, "+
				"including creating more tokens. Set allowed_methods to what it needs.")
	} else if slices.Contains(methods, "add-token") || slices.Contains(methods, "edit-token") {
		resp.Diagnostics.AddAttributeWarning(path.Root("allowed_methods"), "The token can create or widen tokens",
			"A token that may call add-token or edit-token can make a token with no limits at all. Keep it as safe as your Njalla password.")
	}
	if req.State.Raw.IsNull() {
		return
	}
	var state apiTokenModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	for _, l := range tokenLimits {
		if !l.model(&state).IsNull() && l.model(&plan).IsNull() && l.attr != "allowed_methods" {
			resp.Diagnostics.AddAttributeWarning(path.Root(l.attr), "Removing a limit widens the token",
				fmt.Sprintf("Without %s, the token is no longer limited to particular %s.", l.attr, l.what))
		}
	}
}

// limits turns the plan into what add-token and edit-token take. With
// prior, only what changed is sent, and a removed limit is sent as an
// empty list, which is how Njalla removes it.
func (m apiTokenModel) limits(prior *apiTokenModel) njalla.TokenLimits {
	var l njalla.TokenLimits
	if prior == nil || !m.Name.Equal(prior.Name) {
		c := m.Name.ValueString()
		l.Comment = &c
	}
	for _, f := range tokenLimits {
		cur := *f.model(&m)
		if prior != nil && cur.Equal(*f.model(prior)) {
			continue
		}
		if cur.IsNull() {
			if prior != nil {
				*f.limits(&l) = []string{}
			}
			continue
		}
		*f.limits(&l) = setStrings(cur)
	}
	return l
}

// dropped lists what the plan asked for that Njalla didn't store. Njalla
// drops what it doesn't recognise without an error, and a limit that ends
// up empty is no limit, so the token could do more than planned.
func (m apiTokenModel) dropped(t *njalla.Token) []string {
	var out []string
	for _, f := range tokenLimits {
		stored := f.api(t)
		for _, v := range setStrings(*f.model(&m)) {
			if !slices.Contains(stored, v) {
				out = append(out, fmt.Sprintf("%s %q", f.attr, v))
			}
		}
	}
	return out
}

func (r *apiTokenResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan apiTokenModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	t, err := r.client.AddToken(ctx, plan.limits(nil))
	if err != nil {
		resp.Diagnostics.AddError("Adding the API token failed", err.Error())
		return
	}
	if d := plan.dropped(t); len(d) > 0 {
		// The token Njalla made has fewer limits than asked: remove it.
		msg := "Njalla didn't store " + strings.Join(d, ", ") + ", so the token would have been less limited than " +
			"planned. Njalla drops domains and servers that aren't in your account without an error. The token was removed."
		if err := r.client.RemoveToken(ctx, t.Key); err != nil {
			msg = fmt.Sprintf("Njalla didn't store %s. Removing the token it made failed, so remove the token %q "+
				"in the Njalla panel now: it has fewer limits than planned. %s", strings.Join(d, ", "), t.Comment, err)
		}
		resp.Diagnostics.AddError("Njalla dropped some of the token's limits", msg)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, tokenState(t))...)
}

// tokenState fills the state from Njalla's token.
func tokenState(t *njalla.Token) apiTokenModel {
	sum := sha256.Sum256([]byte(t.Key))
	m := apiTokenModel{
		ID:      types.StringValue("sha256:" + hex.EncodeToString(sum[:8])),
		Name:    types.StringValue(t.Comment),
		Key:     types.StringValue(t.Key),
		Created: optString(t.Created),
	}
	for _, f := range tokenLimits {
		*f.model(&m) = stringSet(f.api(t))
	}
	return m
}

func (r *apiTokenResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state apiTokenModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	t, err := r.client.GetToken(ctx, state.Key.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Reading the API token failed", err.Error())
		return
	}
	if t == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, tokenState(t))...)
}

func (r *apiTokenResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state apiTokenModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	key := state.Key.ValueString()
	t, err := r.client.EditToken(ctx, key, plan.limits(&state))
	if err != nil {
		resp.Diagnostics.AddError("Changing the API token failed", err.Error())
		return
	}
	if d := plan.dropped(t); len(d) > 0 {
		// Put the limits back as they were, so the token isn't left wider.
		msg := "Njalla didn't store " + strings.Join(d, ", ") + ". Njalla drops domains and servers that aren't in " +
			"your account without an error. The token's limits were put back as they were."
		if back, err := r.client.EditToken(ctx, key, state.limits(&plan)); err != nil || len(state.dropped(back)) > 0 {
			msg = fmt.Sprintf("Njalla didn't store %s, and putting the old limits back failed. Check the token %q in "+
				"the Njalla panel now: it may have fewer limits than planned. %v", strings.Join(d, ", "), state.Name.ValueString(), err)
		}
		resp.Diagnostics.AddError("Njalla dropped some of the token's limits", msg)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, tokenState(t))...)
}

func (r *apiTokenResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state apiTokenModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.RemoveToken(ctx, state.Key.ValueString()); err != nil && !njalla.IsNoSuchToken(err) {
		resp.Diagnostics.AddError("Removing the API token failed", err.Error())
	}
}

// ImportState takes the token's name, not its key: OpenTofu shows the
// import id in its output.
func (r *apiTokenResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	list, err := r.client.ListTokens(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Listing API tokens failed", err.Error())
		return
	}
	var found []njalla.Token
	for _, t := range list {
		if t.Comment == req.ID {
			found = append(found, t)
		}
	}
	if len(found) != 1 {
		resp.Diagnostics.AddError("Token not found",
			fmt.Sprintf("Import takes the token's name, as shown in the Njalla panel. %d tokens have the name %q; "+
				"give the token a unique name in the panel and import it again.", len(found), req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, tokenState(&found[0]))...)
}

// setStrings returns a set's strings, or nil for a null set.
func setStrings(s types.Set) []string {
	if s.IsNull() || s.IsUnknown() {
		return nil
	}
	out := make([]string, 0, len(s.Elements()))
	for _, e := range s.Elements() {
		if v, ok := e.(types.String); ok {
			out = append(out, v.ValueString())
		}
	}
	return out
}

// stringSet returns the strings as a set, or a null set for none.
func stringSet(v []string) types.Set {
	if len(v) == 0 {
		return types.SetNull(types.StringType)
	}
	elems := make([]attr.Value, len(v))
	for i, s := range v {
		elems[i] = types.StringValue(s)
	}
	s, _ := types.SetValue(types.StringType, elems)
	return s
}

// ipOrPrefixValidator checks a value is an IP address or a network in CIDR
// notation. Njalla would drop anything else, leaving the token usable from
// anywhere.
type ipOrPrefixValidator struct{}

func (ipOrPrefixValidator) Description(context.Context) string {
	return "must be an IP address or a network in CIDR notation, like 203.0.113.7 or 2001:db8::/32"
}

func (v ipOrPrefixValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v ipOrPrefixValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	s := req.ConfigValue.ValueString()
	if _, err := netip.ParseAddr(s); err == nil {
		return
	}
	if _, err := netip.ParsePrefix(s); err == nil {
		return
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid address", fmt.Sprintf("%q %s.", s, v.Description(ctx)))
}
