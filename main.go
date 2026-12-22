// Command terraform-provider-njalla is an OpenTofu and Terraform provider for
// Njalla (https://njal.la).
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/free-kittens/terraform-provider-njalla/internal/provider"
)

// version is set by GoReleaser at release time.
var version = "dev"

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "run the provider with support for debuggers like delve")
	flag.Parse()

	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		// Only used in debug mode. OpenTofu is the preferred path.
		Address: "registry.opentofu.org/free-kittens/njalla",
		Debug:   debug,
	})
	if err != nil {
		log.Fatal(err.Error())
	}
}
