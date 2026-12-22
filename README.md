# Njalla provider for OpenTofu

Manage DNS records at [Njalla](https://njal.la) with [OpenTofu](https://opentofu.org).
It also works with Terraform: every change is tested with both.

> **Status:** early development, not released yet. DNS records only.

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
tofu init
tofu plan
```

Create the token in the Njalla panel's settings. A token can be limited to
some domains, record types and IP addresses. Give it no more than it needs.

## Moving existing records in

Import blocks can find a record by type and name, so you don't have to look up
Njalla's record ids first:

```hcl
import {
  to = njalla_record.mx
  id = "example.com/MX/@"
}
```

If several records share a type and name, add the content:
`example.com/TXT/@/v=spf1 include:spf.migadu.com -all`. The record id works too:
`example.com/12345`.

Records stored in the Njalla panel with a trailing dot (`mail.example.com.`) or
with quotes around a TXT value (`"v=spf1 -all"`) give an empty plan when your
code leaves them out. Values that mean the same to DNS are treated as equal.

## Supported record types

A, AAAA, ANAME, CAA, CNAME, DS, HTTPS, MX, NAPTR, NS, PTR, SRV, SSHFP, SVCB,
TLSA and TXT. See [docs/resources/record.md](docs/resources/record.md) for which
attributes each type takes.

## Known limits

- **Changing a CNAME into an A record** (or the reverse) on the same name means
  one resource is deleted and another created. OpenTofu doesn't promise to do
  the delete first, and DNS doesn't allow a CNAME next to other records on the same name. If the
  apply fails, run it again.
- Not yet: domain settings, DNSSEC, glue records, email forwards, servers, VPNs.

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

## Licence

[MPL-2.0](LICENSE)
