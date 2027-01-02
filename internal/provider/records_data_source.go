package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

var _ datasource.DataSourceWithConfigure = (*recordsDataSource)(nil)

// NewRecordsDataSource returns the njalla_records data source.
func NewRecordsDataSource() datasource.DataSource { return &recordsDataSource{} }

type recordsDataSource struct {
	client *njalla.Client
}

type recordsModel struct {
	ID      types.String      `tfsdk:"id"`
	Domain  types.String      `tfsdk:"domain"`
	Type    types.String      `tfsdk:"type"`
	Name    types.String      `tfsdk:"name"`
	Records []recordItemModel `tfsdk:"records"`
}

type recordItemModel struct {
	ID           types.String `tfsdk:"id"`
	ImportID     types.String `tfsdk:"import_id"`
	Type         types.String `tfsdk:"type"`
	Name         types.String `tfsdk:"name"`
	Content      types.String `tfsdk:"content"`
	RawContent   types.String `tfsdk:"raw_content"`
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

func (d *recordsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_records"
}

func (d *recordsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "The DNS records of a domain at Njalla, optionally filtered by type and name.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The domain.",
				Computed:    true,
			},
			"domain": schema.StringAttribute{
				Description: "The domain to list records for, for example `example.com`. Case and a trailing dot are ignored.",
				Required:    true,
			},
			"type": schema.StringAttribute{
				Description: "Only records of this type, for example `MX`.",
				Optional:    true,
				Validators:  []validator.String{stringvalidator.OneOf(supportedTypes...)},
			},
			"name": schema.StringAttribute{
				Description: "Only records with this name. Use `@` for the domain itself. Case and a trailing dot are ignored.",
				Optional:    true,
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"records": schema.ListNestedAttribute{
				Description: "The matching records, in the order Njalla returns them. Names, content and targets are in the " +
					"same form `njalla_record` stores after an import: no trailing dot on host names and no quotes around " +
					"TXT values. Copied into `njalla_record`, they import with an empty plan. `raw_content` has the value " +
					"exactly as Njalla stores it.",
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":            schema.StringAttribute{Computed: true, Description: "Njalla's id for the record."},
						"import_id":     schema.StringAttribute{Computed: true, Description: "The id to import the record into `njalla_record` with: `<domain>/<id>`."},
						"type":          schema.StringAttribute{Computed: true, Description: "The record type, for example `MX`."},
						"name":          schema.StringAttribute{Computed: true, Description: "The name relative to the domain, `@` for the domain itself."},
						"content":       schema.StringAttribute{Computed: true, Description: "The value, in canonical form."},
						"raw_content":   schema.StringAttribute{Computed: true, Description: "The value exactly as Njalla stores it."},
						"ttl":           schema.Int64Attribute{Computed: true, Description: "Time to live in seconds."},
						"priority":      schema.Int64Attribute{Computed: true, Description: "MX, SRV, HTTPS and SVCB records: the priority."},
						"weight":        schema.Int64Attribute{Computed: true, Description: "SRV records: the weight."},
						"port":          schema.Int64Attribute{Computed: true, Description: "SRV records: the port."},
						"target":        schema.StringAttribute{Computed: true, Description: "HTTPS and SVCB records: the target."},
						"ssh_algorithm": schema.Int64Attribute{Computed: true, Description: "SSHFP records: the key's algorithm number."},
						"ssh_type":      schema.Int64Attribute{Computed: true, Description: "SSHFP records: the fingerprint type."},
						"update_key": schema.StringAttribute{Computed: true, Sensitive: true,
							Description: "Dynamic records only: the secret key for updating the record. Their `content` is null, so the key only appears here."},
						"update_url": schema.StringAttribute{Computed: true, Sensitive: true,
							Description: "Dynamic records only: the URL that sets the record to the caller's address. It contains the key."},
					},
				},
			},
		},
	}
}

func (d *recordsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*njalla.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("Expected *njalla.Client, got %T.", req.ProviderData))
		return
	}
	d.client = c
}

func (d *recordsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg recordsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	domain := normalizeHostname(cfg.Domain.ValueString())
	records, err := d.client.ListRecords(ctx, domain)
	if err != nil {
		resp.Diagnostics.AddError("Listing Njalla records failed", err.Error())
		return
	}

	out := make([]recordItemModel, 0, len(records))
	for _, r := range records {
		if !cfg.Type.IsNull() && !(r.Type == cfg.Type.ValueString()) {
			continue
		}
		if !cfg.Name.IsNull() && normalizeName(r.Name) != normalizeName(cfg.Name.ValueString()) {
			continue
		}
		content := r.Content
		if r.Type == "Dynamic" {
			content = "" // the update key: only in the sensitive update_key
		}
		key, url := dynamicValues(r)
		out = append(out, recordItemModel{
			UpdateKey:    key,
			UpdateURL:    url,
			ID:           types.StringValue(r.ID),
			ImportID:     types.StringValue(domain + "/" + r.ID),
			Type:         types.StringValue(r.Type),
			Name:         types.StringValue(normalizeName(r.Name)),
			Content:      optString(normalizeContent(r.Type, content)),
			RawContent:   optString(content),
			TTL:          types.Int64PointerValue(r.TTL),
			Priority:     types.Int64PointerValue(r.Prio),
			Weight:       types.Int64PointerValue(r.Weight),
			Port:         types.Int64PointerValue(r.Port),
			Target:       optString(normalizeHostname(r.Target)),
			SSHAlgorithm: types.Int64PointerValue(r.SSHAlgorithm),
			SSHType:      types.Int64PointerValue(r.SSHType),
		})
	}

	cfg.ID = types.StringValue(domain)
	cfg.Records = out
	resp.Diagnostics.Append(resp.State.Set(ctx, cfg)...)
}

// optString turns an empty string, which the API leaves out, into null.
func optString(s string) types.String {
	if s == "" {
		return types.StringNull()
	}
	return types.StringValue(s)
}
