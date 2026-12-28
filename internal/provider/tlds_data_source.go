package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

var _ datasource.DataSourceWithConfigure = (*tldsDataSource)(nil)

// NewTLDsDataSource returns the njalla_tlds data source.
func NewTLDsDataSource() datasource.DataSource { return &tldsDataSource{} }

type tldsDataSource struct{ client *njalla.Client }

type tldsModel struct {
	ID   types.String        `tfsdk:"id"`
	TLDs map[string]tldModel `tfsdk:"tlds"`
}

type tldModel struct {
	Price    types.Float64 `tfsdk:"price"`
	MinYears types.Int64   `tfsdk:"min_years"`
	MaxYears types.Int64   `tfsdk:"max_years"`
	DNSSEC   types.Bool    `tfsdk:"dnssec"`
}

func (d *tldsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tlds"
}

func (d *tldsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "The top-level domains you can register at Njalla, with their price and DNSSEC support. " +
			"The list only has TLDs open for new registrations: a TLD Njalla still manages for existing domains can be missing.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{Computed: true, Description: "Always `tlds`."},
			"tlds": schema.MapNestedAttribute{
				Computed: true,
				Description: "The TLDs, keyed by name without the leading dot and in lower case: " +
					"`data.njalla_tlds.all.tlds[\"fyi\"]`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"price": schema.Float64Attribute{Computed: true,
							Description: "The price Njalla lists, in euros, for one year."},
						"min_years": schema.Int64Attribute{Computed: true,
							Description: "The fewest years a registration can be for, where Njalla gives one, such as 2 for `ai`. Null otherwise."},
						"max_years": schema.Int64Attribute{Computed: true,
							Description: "The most years a registration can be for."},
						"dnssec": schema.BoolAttribute{Computed: true,
							Description: "Whether Njalla supports DNSSEC for the TLD."},
					},
				},
			},
		},
	}
}

func (d *tldsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configuredClient(req, &resp.Diagnostics)
}

func (d *tldsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	tlds, err := d.client.GetTLDs(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Listing Njalla TLDs failed", err.Error())
		return
	}
	state := tldsModel{ID: types.StringValue("tlds"), TLDs: make(map[string]tldModel, len(tlds))}
	for name, t := range tlds {
		state.TLDs[name] = tldModel{
			Price:    types.Float64Value(t.Price),
			MinYears: types.Int64PointerValue(t.MinYears),
			MaxYears: types.Int64Value(t.MaxYears),
			DNSSEC:   types.BoolValue(t.DNSSEC),
		}
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}
