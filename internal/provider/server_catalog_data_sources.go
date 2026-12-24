package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

var (
	_ datasource.DataSourceWithConfigure = (*serverListDataSource)(nil)
)

// serverListDataSource is a data source holding one list of names from
// Njalla: njalla_server_types or njalla_server_images.
type serverListDataSource struct {
	client      *njalla.Client
	name        string // the type name after the provider's, and the id
	attr        string // the list attribute
	description string
	attrDesc    string
	list        func(*njalla.Client, context.Context) ([]string, error)
}

// NewServerTypesDataSource returns the njalla_server_types data source.
func NewServerTypesDataSource() datasource.DataSource {
	return &serverListDataSource{
		name: "server_types",
		attr: "types",
		description: "The server types Njalla offers, such as `njalla1`. Njalla lists names only; sizes and " +
			"prices are on its website. Servers cost money: see `njalla_server`.",
		attrDesc: "The server type names, in the order Njalla returns them.",
		list:     (*njalla.Client).ListServerTypes,
	}
}

// NewServerImagesDataSource returns the njalla_server_images data source.
func NewServerImagesDataSource() datasource.DataSource {
	return &serverListDataSource{
		name:        "server_images",
		attr:        "images",
		description: "The operating system images a Njalla server can be installed with, such as `debian13`. `empty` means no operating system.",
		attrDesc:    "The image names, in the order Njalla returns them.",
		list:        (*njalla.Client).ListServerImages,
	}
}

func (d *serverListDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + d.name
}

func (d *serverListDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: d.description,
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true, Description: "Always `" + d.name + "`."},
			d.attr: schema.ListAttribute{Computed: true, ElementType: types.StringType, Description: d.attrDesc},
		},
	}
}

func (d *serverListDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configuredClient(req, &resp.Diagnostics)
}

func (d *serverListDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	names, err := d.list(d.client, ctx)
	if err != nil {
		resp.Diagnostics.AddError("Listing Njalla "+d.attr+" failed", err.Error())
		return
	}
	if names == nil {
		names = []string{}
	}
	list, diags := types.ListValueFrom(ctx, types.StringType, names)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), d.name)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(d.attr), list)...)
}
