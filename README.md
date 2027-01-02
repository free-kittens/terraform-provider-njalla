```ansi

         [0;35m╲  ╲  [0m[0;34m────════[0m[0;35m░▒▓[0m[0;34m████████████████████████████[0m[0;35m▓▒░[0m[0;34m════────[0m[0;35m  ╱  ╱[0m
                  [0;34m╲ ╲[0m      [0;35m╲[0m         [1;35m=^.^=[0m         [0;35m╱[0m      [0;34m╱ ╱[0m

                [1;37m██[0m  [1;37m██[0m           [1;37m████[0m           [1;37m██[0m
               [1;37m███[0m[0;34m▒[0m[1;37m██[0m[0;34m▒▒[0m    [1;37m██[0m  [1;37m██[0m [0;34m▒[0m[1;37m██[0m[0;34m▒[0m [1;37m██[0m      [1;37m██[0m[0;34m▒▒[0m     [1;37m████[0m     [0;35m  ╱╲  [0m
              [1;35m██████[0m[0;34m▒▒[0m    [1;35m██[0m[0;34m▒▒[0m[1;35m██[0m[0;34m▒▒[0m[1;35m██[0m[0;34m▒▒[0m[1;35m██[0m[0;34m▒▒[0m    [1;35m██[0m[0;34m▒▒[0m    [1;35m██[0m [0;34m▒[0m[1;35m██[0m[0;34m▒[0m    [0;35m ╱[0m[0;34m▒▒[0m[0;35m╲ [0m
             [1;35m██[0m[0;34m▒[0m[1;35m███[0m[0;34m▒▒[0m    [1;35m██[0m[0;34m▒▒[0m[1;35m██████[0m[0;34m▒▒[0m[1;35m██[0m[0;34m▒▒[0m    [1;35m██[0m[0;34m▒▒[0m    [1;35m██[0m[0;34m▒▒[0m[1;35m██[0m[0;34m▒▒[0m    [0;35m │[0m[0;34m▒▒[0m[0;35m│ [0m
            [0;35m██[0m[0;34m▒▒[0m[0;35m██[0m[0;34m▒▒[0m    [0;35m██[0m[0;34m▒▒[0m[0;35m██[0m[0;34m▒▒[0m[0;35m██[0m[0;34m▒▒[0m[0;35m██[0m[0;34m▒▒[0m    [0;35m██[0m[0;34m▒▒[0m    [0;35m██████[0m[0;34m▒▒[0m     [0;35m └┬┬┘ [0m
           [0;35m██[0m[0;34m▒▒[0m[0;35m██[0m[0;34m▒▒[0m[0;35m██[0m  [0;35m██[0m[0;34m▒▒[0m[0;35m██[0m[0;34m▒▒[0m[0;35m██[0m[0;34m▒▒[0m[0;35m██[0m[0;34m▒▒[0m    [0;35m██████[0m  [0;35m██[0m[0;34m▒▒[0m[0;35m██[0m[0;34m▒▒[0m      [0;34m  ││  [0m
           [1;35m▌[0m[0;34m▒▒[0m  [0;34m▒▒[0m [0;35m████[0m [0;34m▒▒[0m  [0;34m▒▒[0m  [1;35m▌[0m[0;34m▒[0m[0;35m██████[0m    [0;34m▒▒▒▒▒▒[0m[0;35m██[0m[0;34m▒▒[0m[0;35m██[0m[0;34m▒▒[0m       [0;34m  ││  [0m
           [1;35m▘[0m        [0;34m▒▒▒▒[0m        [1;35m▌[0m  [0;34m▒▒▒▒▒▒[0m          [0;34m▒▒[0m [1;35m▌[0m[0;34m▒▒[0m        [0;34m▁▁▁▁▁▁[0m
                                [1;35m▘[0m                     [1;35m▘[0m

                  [0;34m╱ ╱[0m      [0;35m╱[0m         [1;35m=^.^=[0m         [0;35m╲[0m      [0;34m╲ ╲[0m
   [0;34m────════[0m[0;35m▓▒░[0m   [1;37mopentofu + terraform[0m   [1;35m┼[0m   [1;37mfree-kittens/njalla[0m   [0;35m░▒▓[0m[0;34m════────[0m
```

[![release](https://img.shields.io/github/v/release/free-kittens/terraform-provider-njalla?style=flat-square&color=ab7df8)](https://github.com/free-kittens/terraform-provider-njalla/releases/latest) [![opentofu registry](https://img.shields.io/badge/opentofu_registry-free--kittens%2Fnjalla-4493f8?style=flat-square)](https://search.opentofu.org/provider/free-kittens/njalla/latest) [![terraform registry](https://img.shields.io/badge/terraform_registry-free--kittens%2Fnjalla-ab7df8?style=flat-square)](https://registry.terraform.io/providers/free-kittens/njalla/latest) [![test](https://img.shields.io/github/actions/workflow/status/free-kittens/terraform-provider-njalla/test.yml?branch=main&style=flat-square&label=test)](https://github.com/free-kittens/terraform-provider-njalla/actions/workflows/test.yml) [![license](https://img.shields.io/github/license/free-kittens/terraform-provider-njalla?style=flat-square&color=4493f8)](LICENSE)

# Njalla provider for OpenTofu

Manage DNS records, domain settings, servers, VPNs and API tokens at
[Njalla](https://njal.la) with [OpenTofu](https://opentofu.org).
It also works with Terraform: every change is tested with both, and it is
on both the [OpenTofu](https://search.opentofu.org/provider/free-kittens/njalla/latest)
and the [Terraform](https://registry.terraform.io/providers/free-kittens/njalla/latest)
registry, as `free-kittens/njalla`. On the Terraform registry it starts at
v0.4.1: v0.3.0 and v0.4.0 are only on the OpenTofu registry.

Built with the same care for privacy as Njalla: the provider talks only to
Njalla, sends no telemetry and never logs your token or records. See
[Privacy](#privacy).

> **Status:** v0.6.0: DNS records, domains, servers, VPNs and API tokens.
> Next is v1.0.0, with complete guides and examples: see the
> [roadmap](ROADMAP.md).

## Use

```hcl
terraform {
  required_providers {
    njalla = {
      source = "free-kittens/njalla"
    }
  }
}

# The token is read from NJALLA_API_TOKEN.
provider "njalla" {}

resource "njalla_record" "mx" {
  domain   = "example.com"
  name     = "@"
  type     = "MX"
  content  = "aspmx1.migadu.com"
  priority = 10
}
```

```sh
export NJALLA_API_TOKEN=...
tofu init      # or: terraform init
tofu plan      # or: terraform plan
```

New to this? [Getting started](docs/guides/getting-started.md) goes through it
step by step, and [A domain, a server and its DNS](docs/guides/complete-setup.md)
is a complete example.

Create the token in the Njalla panel's settings. A token can be limited to
some domains, record types and IP addresses. Give it no more than it needs.
Further tokens, such as one for ACME challenges, can then be managed with
the [`njalla_api_token`](docs/resources/api_token.md) resource: see
[A token for ACME certificates](docs/guides/acme-token.md).

## Privacy

People choose Njalla for privacy, so this provider puts it first.

- **It only talks to Njalla.** The provider makes no calls anywhere except the
  API endpoint you configure: no telemetry, no analytics, no update checks.
- **It doesn't log your data.** The provider never logs your token, your
  domains or your records. The token is marked sensitive, so OpenTofu and
  Terraform hide it in plans and output.
- **It says little about you.** The User-Agent is
  `terraform-provider-njalla/<version>` and nothing about your system.
- **It works through a proxy and over Tor.** The standard `HTTPS_PROXY` and
  `NO_PROXY` environment variables are respected, and `endpoint` can point at
  Njalla's onion service. See
  [Over Tor](docs/index.md#over-tor). With an onion endpoint and no proxy the
  provider stops instead of looking the name up in DNS.

Some things are outside the provider's control:

- **Your state holds your records.** Every record you manage is stored in the
  state file, wherever you keep it. OpenTofu can
  [encrypt state](https://opentofu.org/docs/language/state/encryption/) at rest.
  The API token is never written to state.
- **Downloads go through GitHub.** The registries serve the provider's
  releases from GitHub. To install it from a folder of your own instead,
  with no registry, local encrypted state and the API over Tor, see
  [Without third parties](docs/guides/without-third-parties.md).
- **Your CLI may make its own calls.** For example, Terraform contacts
  HashiCorp's checkpoint service unless `CHECKPOINT_DISABLE` is set.

Contributors follow these rules too: see
[CONTRIBUTING.md](CONTRIBUTING.md#privacy-rules).

## Moving existing records in

Coming from [Sighery/njalla](https://github.com/Sighery/terraform-provider-njalla)?
`moved` blocks hand its records over without touching them at Njalla: see
[Moving from Sighery/njalla](docs/guides/moving-from-sighery.md).

For records made in the Njalla panel or elsewhere, import blocks can find a
record by type and name, so you don't have to look up Njalla's record ids
first:

```hcl
import {
  to = njalla_record.mx
  id = "example.com/MX/@"
}
```

If several records share a type and name, add the content:
`example.com/TXT/@/v=spf1 include:spf.migadu.com -all`. The record id works too:
`example.com/12345`.

To adopt many records at once, the
[`njalla_records` data source](docs/data-sources/records.md#adopting-existing-records)
lists them with ready-made import ids.

Records stored in the Njalla panel with a trailing dot (`mail.example.com.`) or
with quotes around a TXT value (`"v=spf1 -all"`) give an empty plan when your
code leaves them out. Values that mean the same to DNS are treated as equal.

## Supported record types

A, AAAA, ANAME, CAA, CNAME, DS, Dynamic, HTTPS, MX, NAPTR, NS, PTR, SRV, SSHFP,
SVCB, TLSA and TXT. See [docs/resources/record.md](docs/resources/record.md) for
which attributes each type takes, and its
[Dynamic DNS section](docs/resources/record.md#dynamic-dns) for keeping the
update key private.

## Changing a CNAME into an A record

DNS doesn't allow a CNAME next to any other record with the same name, and
Njalla refuses one. Two ways to switch, both work:

- **Change `type` on the same resource** (and `content` with it). The record
  is edited in place and keeps its id, so the name is never without a record.
- **Replace one resource with another.** OpenTofu deletes the old record and
  creates the new one at the same time. If Njalla refuses the new record
  because the old one isn't gone yet, the provider waits up to 30 seconds for
  it.

## Known limits

- Some of the API is left out on purpose: registering and renewing domains,
  payments and the wallet, and one-off actions such as restarting a server.
  See [Not planned](ROADMAP.md#not-planned) in the roadmap for why.

## When something breaks

Anyone who installs `free-kittens/njalla` from the OpenTofu or Terraform
registry depends on it. The registries don't say who that is, so problems
are announced here on GitHub:

- **A broken release:** a pinned issue, open until a fixed version is
  out. A published version never changes, so the fix is always a new
  version, and the changelog says which versions were affected.
- **A security problem:** a security advisory, as in
  [SECURITY.md](SECURITY.md), and a `Security` entry in the changelog.

To hear about fixes, choose **Watch → Custom → Releases** at the top of
the repository: every fix comes as a release, and its notes say what was
broken. Add **Issues** to also hear when a problem is first known.

After anything that hurt, a short write-up of what happened, why, and what
changed so it doesn't happen again goes in [post-mortems](post-mortems).

## Development

Needs Go and `tofu`. `terraform` is optional.

```sh
make test            # fake Njalla API, with tofu
make test-terraform  # the same with terraform
make test-all        # both
```

`go test` never touches a real account: the tests run against an in-memory
fake of the API ([internal/njalla/njallatest](internal/njalla/njallatest)).

To run the same tests against the real API, use a domain that holds nothing
you care about:

```sh
export NJALLA_API_TOKEN=...       # limited to the test domain
export NJALLA_TEST_DOMAIN=...
make testacc                      # or testacc-terraform
```

The server tests order real servers, which Njalla bills for, so they are
skipped unless `NJALLA_TEST_SERVERS=1` is set too. The token then also needs
the server methods.

Commit messages follow [Conventional Commits](https://www.conventionalcommits.org)
and releases use [Semantic Versioning](https://semver.org). See
[CONTRIBUTING.md](CONTRIBUTING.md).

## Why a new provider

[Sighery/terraform-provider-njalla](https://github.com/Sighery/terraform-provider-njalla)
ran DNS for mahoney.nu for years, and showed that Njalla's API was a good fit for
OpenTofu and Terraform. This provider is a new codebase, but it wouldn't exist
without that one. Thank you.

By the end of 2026 it had stood still for a while:

- The last release, v0.10.0, is from August 2022.
- SRV records were requested in November 2022 ([#69](https://github.com/Sighery/terraform-provider-njalla/issues/69))
  and are still missing. Migadu, for one, suggests SRV records.
- Five pull requests are open and unmerged, including support for servers and
  domain registration ([#74](https://github.com/Sighery/terraform-provider-njalla/pull/74))
  and dependency updates such as `golang.org/x/net`.

Using it to move mahoney.nu's DNS into code showed some gaps:

| With the old provider | Here |
|---|---|
| Importing needs Njalla's record id | Import by `<domain>/<type>/<name>` |
| `mail.example.com.` and `mail.example.com` show up as a change | Treated as equal |
| A TXT value stored with quotes shows up as a change | Treated as equal |
| No SRV records | SRV supported |
| One resource per record type (`njalla_record_a`, `njalla_record_mx`, …) | One `njalla_record` with a `type` |

It is also built on HashiCorp's older plugin library, SDKv2. This one uses the
[Plugin Framework](https://developer.hashicorp.com/terraform/plugin/framework),
which HashiCorp recommends for new providers. It tells an unset value from
an empty one, validates at plan time and speaks plugin protocol version 6.

Starting over was simpler than taking over: a fresh design could fix the
import and normalisation problems at the root, and OpenTofu could be the
first-class target from day one.

## Licence

[MPL-2.0](LICENSE)
