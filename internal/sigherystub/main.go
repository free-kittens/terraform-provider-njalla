// Command sigherystub stands in for Sighery/njalla v0.10.0 in the migration
// test. While moving resources to njalla_record, OpenTofu and Terraform load
// the old provider's schema for the old state, and nothing more. This serves
// the same record schemas, so the test runs without downloading the real
// provider. It can't manage records: every change is refused.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	pschema "github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

func main() {
	debug := flag.Bool("debug", false, "run in debug mode")
	flag.Parse()
	err := providerserver.Serve(context.Background(), func() provider.Provider { return stub{} },
		providerserver.ServeOpts{Address: "registry.terraform.io/sighery/njalla", Debug: *debug})
	if err != nil {
		log.Fatal(err)
	}
}

type stub struct{}

func (stub) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "njalla"
}

func (stub) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = pschema.Schema{Attributes: map[string]pschema.Attribute{
		"api_token": pschema.StringAttribute{Optional: true, Sensitive: true},
	}}
}

func (stub) Configure(context.Context, provider.ConfigureRequest, *provider.ConfigureResponse) {}

func (stub) DataSources(context.Context) []func() datasource.DataSource { return nil }

func (stub) Resources(context.Context) []func() resource.Resource {
	var out []func() resource.Resource
	for _, t := range []string{"a", "aaaa", "caa", "cname", "mx", "naptr", "ns", "ptr", "tlsa", "txt"} {
		out = append(out, func() resource.Resource { return record{t} })
	}
	return out
}

type record struct{ typ string }

func (r record) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_record_" + r.typ
}

// Schema matches Sighery/njalla v0.10.0: every record type has these
// attributes, MX also has priority.
func (r record) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := map[string]schema.Attribute{
		"id":      schema.StringAttribute{Computed: true},
		"domain":  schema.StringAttribute{Required: true},
		"name":    schema.StringAttribute{Required: true},
		"ttl":     schema.Int64Attribute{Required: true},
		"content": schema.StringAttribute{Required: true},
	}
	if r.typ == "mx" {
		attrs["priority"] = schema.Int64Attribute{Required: true}
	}
	resp.Schema = schema.Schema{Attributes: attrs}
}

func (record) Create(_ context.Context, _ resource.CreateRequest, resp *resource.CreateResponse) {
	resp.Diagnostics.AddError("Stub provider", "sigherystub can't create records.")
}

func (record) Read(context.Context, resource.ReadRequest, *resource.ReadResponse) {}

func (record) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError("Stub provider", "sigherystub can't change records.")
}

func (record) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddError("Stub provider", "sigherystub can't delete records.")
}
