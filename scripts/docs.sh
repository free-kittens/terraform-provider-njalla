#!/bin/sh
# Generates docs/ from the provider's schema, the templates in templates/ and
# the examples in examples/, then checks the layout the registries expect.
#
# tfplugindocs would normally download a Terraform binary to read the schema.
# Instead, OpenTofu reads it from a freshly built provider, and tfplugindocs
# only renders. Nothing is downloaded and no account is needed.
set -eu

TOFU="${TOFU:-$(command -v tofu)}"
root="$(cd "$(dirname "$0")/.." && pwd)"
work="$(mktemp -d)"
# On Windows, Git Bash's /tmp/... means nothing to OpenTofu.
if command -v cygpath > /dev/null; then work="$(cygpath -m "$work")"; fi
trap 'rm -rf "$work"' EXIT

go build -C "$root" -o "$work/bin/terraform-provider-njalla$(go env GOEXE)" .

cat > "$work/cli.rc" <<RC
provider_installation {
  dev_overrides {
    "registry.opentofu.org/free-kittens/njalla" = "$work/bin"
  }
  direct {}
}
RC

mkdir "$work/config"
cat > "$work/config/main.tf" <<'TF'
terraform {
  required_providers {
    njalla = {
      source = "free-kittens/njalla"
    }
  }
}
TF

(
  cd "$work/config"
  TF_CLI_CONFIG_FILE="$work/cli.rc" TF_IN_AUTOMATION=1 "$TOFU" providers schema -json > "$work/schema.json"
)

# tfplugindocs looks the provider up as "njalla" or under
# registry.terraform.io/hashicorp/; OpenTofu keys it by its real address.
sed 's|"registry.opentofu.org/free-kittens/njalla":|"njalla":|' "$work/schema.json" > "$work/schema-njalla.json"

cd "$root"
go tool tfplugindocs generate \
  --provider-name njalla \
  --rendered-provider-name Njalla \
  --providers-schema "$work/schema-njalla.json"

go tool tfplugindocs validate \
  --provider-name njalla \
  --providers-schema "$work/schema-njalla.json"
