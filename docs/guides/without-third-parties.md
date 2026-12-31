---
page_title: "Without third parties"
subcategory: ""
description: |-
  Use the provider from a copy you checked, with no registry, no remote state and the API over Tor.
---

# Without third parties

People choose Njalla so that fewer parties know what they own. Used the usual
way, OpenTofu adds a few: GitHub and a registry serve the provider, a cloud
bucket often keeps the state, and your network sees you talking to Njalla.
This guide sets things up so that, once it's in place, OpenTofu talks to
Njalla only, over Tor:

- **The provider** comes from a folder on your machine, a release you checked
  or a build from source, never from a registry.
- **The state** stays in a file next to your configuration, encrypted with a
  passphrase.
- **The API** is reached over Tor, through Njalla's onion service.

It needs OpenTofu 1.8 or newer. Terraform can't encrypt its state. The rest
works with Terraform too, with `registry.terraform.io` instead of
`registry.opentofu.org` in the mirror's folders and in `include`, and the CLI
configuration in `TF_CLI_CONFIG_FILE` or `~/.terraformrc`.

## 1. Get a provider you checked

Do this once per version, on a machine you trust. Either way ends with a
provider in a folder, the *mirror*, here `/srv/opentofu/providers`.

### A release, checked against its signature

The release files can come from anywhere, a copy someone gave you as well as
GitHub, because what you check is the signature, not where they came from.
You need, for your platform (here `linux_amd64`):

- `terraform-provider-njalla_0.5.0_linux_amd64.zip`
- `terraform-provider-njalla_0.5.0_SHA256SUMS`
- `terraform-provider-njalla_0.5.0_SHA256SUMS.sig`

The signing key is published by both registries. Fetch it from both, once,
and check they're the same key:

```shell
for r in registry.opentofu.org registry.terraform.io; do
  curl -s "https://$r/v1/providers/free-kittens/njalla/0.5.0/download/linux/amd64" \
    | jq -r '.signing_keys.gpg_public_keys[0].ascii_armor' > "key-$r.asc"
  gpg --show-keys --with-fingerprint "key-$r.asc" | grep -A1 '^pub'
done
```

Both should show the fingerprint
`675D 4E2C 8E29 B3C0 F858  E061 F197 89C3 79D4 4BAB`. Import it, then check
the signature and the zip:

```shell
gpg --import key-registry.opentofu.org.asc
gpg --verify terraform-provider-njalla_0.5.0_SHA256SUMS.sig terraform-provider-njalla_0.5.0_SHA256SUMS
sha256sum --ignore-missing -c terraform-provider-njalla_0.5.0_SHA256SUMS
```

`gpg` should say `Good signature from "terraform-provider-njalla releases"`,
and `sha256sum` should say `OK` for the zip. On macOS, use
`shasum -a 256 --ignore-missing -c`. Then put the zip in the mirror as it is:

```shell
mkdir -p /srv/opentofu/providers/registry.opentofu.org/free-kittens/njalla
cp terraform-provider-njalla_0.5.0_linux_amd64.zip \
  /srv/opentofu/providers/registry.opentofu.org/free-kittens/njalla/
```

Keep the key. For the next version you only check the new release's
signature against it.

### A build from source

From a copy of the source you trust, at the version you want. `go.sum` holds
the hash of every module the provider uses, so Go refuses a module that
doesn't match, wherever it came from. Fetch the modules once into a `vendor`
folder:

```shell
go mod vendor
```

From then on the build needs no network at all: `GOPROXY=off` stops Go from
fetching anything, and `GOTOOLCHAIN=local` uses the Go you installed (1.26 or
newer) instead of downloading the one `go.mod` names.

```shell
v=0.5.0 platform=linux_amd64
dir=/srv/opentofu/providers/registry.opentofu.org/free-kittens/njalla/$v/$platform
GOFLAGS=-mod=vendor GOPROXY=off GOTOOLCHAIN=local \
  go build -trimpath -ldflags "-s -w -X main.version=$v" \
  -o "$dir/terraform-provider-njalla_v$v" .
```

## 2. Install only from the mirror

OpenTofu's CLI configuration says where providers come from. This one has
only the mirror, so OpenTofu never asks a registry, and a provider that isn't
in the mirror isn't installed:

```terraform
# OpenTofu's CLI configuration: point TF_CLI_CONFIG_FILE at this file.
#
# Providers are installed only from the folder below. There is no `direct`
# block, so OpenTofu never asks a registry, and a provider that isn't in the
# folder isn't installed at all.
provider_installation {
  filesystem_mirror {
    path    = "/srv/opentofu/providers"
    include = ["registry.opentofu.org/free-kittens/njalla"]
  }
}
```

Save it, for example as `~/.config/opentofu/cli.tofurc`, and point
`TF_CLI_CONFIG_FILE` at it.

## 3. The configuration

```terraform
terraform {
  required_providers {
    njalla = {
      source = "free-kittens/njalla"
      # Exactly the version in your mirror, the one you checked.
      version = "0.5.0"
    }
  }

  # The state stays in terraform.tfstate next to this file (the local
  # backend), encrypted with a key made from a passphrase. Plans saved with
  # -out are encrypted too. Without the passphrase, neither can be read.
  encryption {
    key_provider "pbkdf2" "passphrase" {
      passphrase = var.state_passphrase
    }
    method "aes_gcm" "default" {
      keys = key_provider.pbkdf2.passphrase
    }
    state {
      method   = method.aes_gcm.default
      enforced = true
    }
    plan {
      method   = method.aes_gcm.default
      enforced = true
    }
  }
}

# At least 16 characters. Set it with TF_VAR_state_passphrase, never in a file.
variable "state_passphrase" {
  type      = string
  sensitive = true
}

# Njalla's API over Tor, through HTTPS_PROXY.
provider "njalla" {
  endpoint = "https://njallalafimoej5i4eg7vlnqjvmb6zhdh27qxcatdn647jtwwwui3nad.onion/api/1/"
}

resource "njalla_record" "www" {
  domain  = "example.com"
  name    = "www"
  type    = "A"
  content = "192.0.2.10"
}
```

- `version` pins exactly the version you checked.
- There is no `backend` block, so the state is the file `terraform.tfstate`
  next to the configuration. `encryption` encrypts it, and plans saved with
  `-out`, with a key made from your passphrase. `enforced = true` makes
  OpenTofu refuse to write either unencrypted.
- `endpoint` is Njalla's onion service. See [Over Tor](../index.md#over-tor).

## 4. Run it

With Tor running on the same machine:

```shell
export TF_CLI_CONFIG_FILE=~/.config/opentofu/cli.tofurc
export HTTPS_PROXY=socks5h://127.0.0.1:9050
read -rs TF_VAR_state_passphrase && export TF_VAR_state_passphrase
read -rs NJALLA_API_TOKEN && export NJALLA_API_TOKEN
tofu init
tofu apply
```

`read -rs` keeps the passphrase and the token out of your shell history.
`tofu init` needs the passphrase too.

`tofu init` says the provider is `unauthenticated`: a folder has no signature
for OpenTofu to check, which is why you checked it in step 1. It also writes
`.terraform.lock.hcl` with the provider's hash. Keep that file with your
configuration: if the provider in the mirror changes, `tofu init` refuses it.
The lock file has the hash for your platform only. On another platform, run
`tofu providers lock -fs-mirror=/srv/opentofu/providers -platform=linux_amd64`
with that platform's provider in the mirror.

## What's left

- **The state is only on your machine.** Back up `terraform.tfstate` and the
  configuration; the state is encrypted, so the backup can be anywhere. Keep
  the passphrase apart from it, in a password manager. Without the passphrase
  the state can't be read, but the records still exist at Njalla, and you can
  [import](../resources/record.md#import) them again.
- **Njalla.** It sees your API calls, but over Tor not your address.
- **Getting the tools.** OpenTofu, Go and Tor have to come from somewhere
  once. With this setup OpenTofu itself makes no calls: the provider's tests
  run this example with every connection going through a stand-in for Tor
  that only knows Njalla's onion name.
