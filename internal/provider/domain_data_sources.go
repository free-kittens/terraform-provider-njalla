package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

var (
	_ datasource.DataSourceWithConfigure = (*domainDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*domainsDataSource)(nil)
)

// NewDomainDataSource returns the njalla_domain data source.
func NewDomainDataSource() datasource.DataSource { return &domainDataSource{} }

// NewDomainsDataSource returns the njalla_domains data source.
func NewDomainsDataSource() datasource.DataSource { return &domainsDataSource{} }

type domainDataSource struct{ client *njalla.Client }

type domainsDataSource struct{ client *njalla.Client }

type domainModel struct {
	ID             types.String `tfsdk:"id"`
	Name           types.String `tfsdk:"name"`
	Status         types.String `tfsdk:"status"`
	Expiry         types.String `tfsdk:"expiry"`
	Autorenew      types.Bool   `tfsdk:"autorenew"`
	Locked         types.Bool   `tfsdk:"locked"`
	MailForwarding types.Bool   `tfsdk:"mail_forwarding"`
	DNSSECEnabled  types.Bool   `tfsdk:"dnssec_enabled"`
	DNSSECType     types.String `tfsdk:"dnssec_type"`
	MaxNameservers types.Int64  `tfsdk:"max_nameservers"`
	MaxStaticPages types.Int64  `tfsdk:"max_static_pages"`
}

type domainsModel struct {
	ID      types.String         `tfsdk:"id"`
	Domains []domainSummaryModel `tfsdk:"domains"`
}

type domainSummaryModel struct {
	Name      types.String `tfsdk:"name"`
	Status    types.String `tfsdk:"status"`
	Expiry    types.String `tfsdk:"expiry"`
	Autorenew types.Bool   `tfsdk:"autorenew"`
}

const (
	statusDescription    = "The domain's status at Njalla, for example `active`."
	expiryDescription    = "When the registration runs out, as Njalla gives it, for example `2027-12-22T13:55:59Z`."
	autorenewDescription = "Whether Njalla renews the domain automatically."
)

func (d *domainDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domain"
}

func (d *domainDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A domain in your Njalla account. Njalla leaves out settings that don't apply to a domain, " +
			"for example `locked` on a TLD that can't be locked, and those are null. The domain's whois contacts are not read.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{Computed: true, Description: "The domain name."},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The domain, for example `example.com`. Case and a trailing dot are ignored.",
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"status":          schema.StringAttribute{Computed: true, Description: statusDescription},
			"expiry":          schema.StringAttribute{Computed: true, Description: expiryDescription},
			"autorenew":       schema.BoolAttribute{Computed: true, Description: autorenewDescription},
			"locked":          schema.BoolAttribute{Computed: true, Description: "Whether the domain is locked against transfers."},
			"mail_forwarding": schema.BoolAttribute{Computed: true, Description: "Whether Njalla's email forwarding is turned on."},
			"dnssec_enabled":  schema.BoolAttribute{Computed: true, Description: "Whether DNSSEC is turned on."},
			"dnssec_type":     schema.StringAttribute{Computed: true, Description: "The kind of DNSSEC data the registry takes, for example `dsData`."},
			"max_nameservers": schema.Int64Attribute{Computed: true, Description: "How many custom name servers the domain can have."},
			"max_static_pages": schema.Int64Attribute{Computed: true,
				Description: "How many static pages Njalla can host for the domain."},
		},
	}
}

func (d *domainDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configuredClient(req, &resp.Diagnostics)
}

func (d *domainDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg domainModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	dom, err := d.client.GetDomain(ctx, normalizeHostname(cfg.Name.ValueString()))
	if err != nil {
		resp.Diagnostics.AddError("Reading Njalla domain failed", err.Error())
		return
	}
	state := domainModel{
		ID:             types.StringValue(dom.Name),
		Name:           cfg.Name,
		Status:         optString(dom.Status),
		Expiry:         optString(dom.Expiry),
		Autorenew:      types.BoolPointerValue(dom.Autorenew),
		Locked:         types.BoolPointerValue(dom.Locked),
		MailForwarding: types.BoolPointerValue(dom.MailForwarding),
		DNSSECEnabled:  types.BoolPointerValue(dom.DNSSECEnabled),
		DNSSECType:     optString(dom.DNSSECType),
		MaxNameservers: types.Int64PointerValue(dom.MaxNameservers),
		MaxStaticPages: types.Int64PointerValue(dom.MaxStaticPages),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (d *domainsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domains"
}

func (d *domainsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "The domains in your Njalla account that the API token can see. A token limited to some domains only sees those.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{Computed: true, Description: "Always `domains`."},
			"domains": schema.ListNestedAttribute{
				Computed:    true,
				Description: "The domains, in the order Njalla returns them. Use `njalla_domain` for a domain's settings.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name":      schema.StringAttribute{Computed: true, Description: "The domain name."},
						"status":    schema.StringAttribute{Computed: true, Description: statusDescription},
						"expiry":    schema.StringAttribute{Computed: true, Description: expiryDescription},
						"autorenew": schema.BoolAttribute{Computed: true, Description: autorenewDescription},
					},
				},
			},
		},
	}
}

func (d *domainsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configuredClient(req, &resp.Diagnostics)
}

func (d *domainsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	list, err := d.client.ListDomains(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Listing Njalla domains failed", err.Error())
		return
	}
	state := domainsModel{ID: types.StringValue("domains"), Domains: make([]domainSummaryModel, 0, len(list))}
	for _, dom := range list {
		state.Domains = append(state.Domains, domainSummaryModel{
			Name:      types.StringValue(dom.Name),
			Status:    optString(dom.Status),
			Expiry:    optString(dom.Expiry),
			Autorenew: types.BoolPointerValue(dom.Autorenew),
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// configuredClient takes the client the provider configured, or nil before
// the provider is configured.
func configuredClient(req datasource.ConfigureRequest, diags *diag.Diagnostics) *njalla.Client {
	if req.ProviderData == nil {
		return nil
	}
	c, ok := req.ProviderData.(*njalla.Client)
	if !ok {
		diags.AddError("Unexpected provider data", fmt.Sprintf("Expected *njalla.Client, got %T.", req.ProviderData))
	}
	return c
}
