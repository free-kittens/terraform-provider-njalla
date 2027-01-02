// Package provider implements the Njalla provider for OpenTofu and Terraform.
package provider

import (
	"context"
	"net/http"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/free-kittens/terraform-provider-njalla/internal/njalla"
)

const (
	envToken    = "NJALLA_API_TOKEN"
	envEndpoint = "NJALLA_API_ENDPOINT"
)

var _ provider.Provider = (*njallaProvider)(nil)

type njallaProvider struct {
	version string
}

type providerModel struct {
	APIToken types.String `tfsdk:"api_token"`
	Endpoint types.String `tfsdk:"endpoint"`
}

// New returns a constructor for the provider.
func New(version string) func() provider.Provider {
	return func() provider.Provider { return &njallaProvider{version: version} }
}

func (p *njallaProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "njalla"
	resp.Version = p.version
}

func (p *njallaProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manage DNS records, domains, servers, VPNs and API tokens at Njalla.",
		Attributes: map[string]schema.Attribute{
			"api_token": schema.StringAttribute{
				Description: "Njalla API token. Can also be set with the `" + envToken + "` environment variable, which keeps it out of your code.",
				Optional:    true,
				Sensitive:   true,
			},
			"endpoint": schema.StringAttribute{
				Description: "API endpoint. Defaults to `" + njalla.DefaultEndpoint + "`. Set it to Njalla's onion service, `" + njalla.OnionEndpoint + "`, to use the API over Tor; `HTTPS_PROXY` must then point at Tor's SOCKS port. Can also be set with `" + envEndpoint + "`.",
				Optional:    true,
			},
		},
	}
}

func (p *njallaProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if cfg.APIToken.IsUnknown() || cfg.Endpoint.IsUnknown() {
		// Values come from resources that don't exist yet. Configure is
		// called again once they are known.
		return
	}

	token := os.Getenv(envToken)
	if !cfg.APIToken.IsNull() {
		token = cfg.APIToken.ValueString()
	}
	if token == "" {
		resp.Diagnostics.AddAttributeError(path.Root("api_token"), "Missing Njalla API token",
			"Set api_token in the provider block or the "+envToken+" environment variable. Tokens are created in the Njalla panel's settings.")
		return
	}

	endpoint := njalla.DefaultEndpoint
	if v := os.Getenv(envEndpoint); v != "" {
		endpoint = v
	}
	if !cfg.Endpoint.IsNull() {
		endpoint = cfg.Endpoint.ValueString()
	}

	if err := njalla.CheckProxy(endpoint, http.ProxyFromEnvironment); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("endpoint"), "Onion endpoint without a proxy", err.Error())
		return
	}

	client := njalla.New(token,
		njalla.WithEndpoint(endpoint),
		njalla.WithUserAgent("terraform-provider-njalla/"+p.version),
	)
	resp.ResourceData = client
	resp.DataSourceData = client
}

func (p *njallaProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{NewRecordResource, NewDomainSettingsResource, NewDNSSECRecordResource, NewGlueRecordResource, NewEmailForwardResource, NewVPNResource, NewAPITokenResource, NewServerResource}
}

func (p *njallaProvider) DataSources(context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{NewRecordsDataSource, NewDomainDataSource, NewDomainsDataSource, NewServerTypesDataSource, NewServerImagesDataSource, NewTLDsDataSource}
}
