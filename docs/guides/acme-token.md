---
page_title: "A token for ACME certificates"
subcategory: ""
description: |-
  Make a Njalla API token that can only answer ACME DNS challenges, and use it with lego or acme.sh.
---

# A token for ACME certificates

An ACME client such as [lego](https://go-acme.github.io/lego/) gets a
certificate from Let's Encrypt by adding a TXT record under
`_acme-challenge`. It needs a Njalla API token on the server for that, and a
token without limits there could change everything in your account. This
guide makes one that can only do this job.

## Keep it in a configuration of its own

The token that runs this configuration needs `add-token`, `edit-token`,
`list-tokens` and `remove-token`. With those it can read every token in your
account and make new ones without limits, so it is as powerful as your Njalla
password:

- Use it only here, run from your own machine, and not in CI.
- The state holds the new token's key. Keep it private, for example with
  [OpenTofu's state encryption](https://opentofu.org/docs/language/state/encryption/).

## The configuration

```terraform
terraform {
  required_providers {
    njalla = {
      source  = "free-kittens/njalla"
      version = "~> 0.6.0"
    }
  }
}

# The token is read from NJALLA_API_TOKEN. It manages other tokens, so it is
# as powerful as your Njalla password: see the guide.
provider "njalla" {}

resource "njalla_api_token" "acme" {
  name = "acme for example.com"

  # Only from the machine that renews the certificates.
  allowed_ips = ["203.0.113.7"]

  # Only TXT records under _acme-challenge, on one domain.
  allowed_domains  = ["example.com"]
  allowed_prefixes = ["_acme-challenge"]
  allowed_types    = ["TXT"]

  # What lego calls. acme.sh also needs "get-domain".
  allowed_methods = ["add-record", "remove-record", "list-records"]
}

output "acme_token" {
  value     = njalla_api_token.acme.key
  sensitive = true
}
```

Set `allowed_ips` to the address your server uses for outgoing connections. If
it has both, add its IPv4 and its IPv6 address.

Njalla drops a limit it can't use without an error, such as a domain that
isn't in your account. The provider checks for that and fails instead of
leaving you with a wider token: see
[njalla_api_token](../resources/api_token.md#limits-that-njalla-drops).

## Put the key on the server

After `tofu apply`, this writes the key to a file only root can read, without
showing it:

```shell
tofu output -raw acme_token | ssh root@203.0.113.7 'umask 077 && cat > /root/njalla-acme-token'
```

## Use it

**lego** reads the token from a file (this is the command for lego 5):

```shell
NJALLA_TOKEN_FILE=/root/njalla-acme-token \
  lego run --dns njalla -d example.com -d '*.example.com'
```

**acme.sh** also looks the domain up, so add `"get-domain"` to
`allowed_methods`:

```shell
NJALLA_Token="$(cat /root/njalla-acme-token)" \
  acme.sh --issue --dns dns_njalla -d example.com -d '*.example.com'
```

acme.sh saves the token in its own configuration for renewals.

## Replace the key

```shell
tofu apply -replace=njalla_api_token.acme
```

This removes the old token and makes a new one. Put the new key on the server
straight after, before the next renewal.
