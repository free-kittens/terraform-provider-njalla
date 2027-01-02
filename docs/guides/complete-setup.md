---
page_title: "A domain, a server and its DNS"
subcategory: ""
description: |-
  A complete example: domain settings, a server, and the DNS records for a website and mail.
---

# A domain, a server and its DNS

A complete configuration for a domain with a website on a Njalla server and
mail somewhere else. New to the provider? Read
[Getting started](getting-started.md) first.

~> **This costs money.** Applying it orders a server, and Njalla takes a
month's payment from your wallet. With `autorenew = true` it takes another
payment each time the server is about to expire. Destroying the server doesn't refund the time left.

## The token

Limit the token to your domain, and to these API methods:

| For | Methods |
|---|---|
| Domain settings | `get-domain`, `edit-domain` |
| Records | `list-records`, `add-record`, `edit-record`, `remove-record` |
| The server | `add-server`, `get-server`, `list-servers`, `edit-server`, `reset-server`, `remove-server`, `check-task` |

A token can be limited to servers by id, but a server that doesn't exist yet
has none. Without that limit, the token can change and remove every server in
your account.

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

# The token is read from NJALLA_API_TOKEN.
provider "njalla" {}

locals {
  domain = "example.com"

  # Where mail for the domain is delivered, by priority.
  mx = {
    "aspmx1.migadu.com" = 10
    "aspmx2.migadu.com" = 20
  }
}

resource "njalla_domain_settings" "this" {
  domain = local.domain
  dnssec = true
  locked = true
}

# Creating this orders a server and pays for one month from your wallet.
resource "njalla_server" "web" {
  name         = "web"
  type         = "njalla1"
  os           = "debian13"
  ssh_key      = file("~/.ssh/id_ed25519.pub")
  reverse_name = local.domain

  # Njalla renews it from your wallet. Without this the server expires when
  # the month is over.
  autorenew = true

  lifecycle {
    # Destroying the server deletes everything on it.
    prevent_destroy = true
  }
}

# The website: example.com on the server, and www pointing at it.
resource "njalla_record" "apex_a" {
  domain  = local.domain
  name    = "@"
  type    = "A"
  content = njalla_server.web.ipv4_address
}

resource "njalla_record" "apex_aaaa" {
  domain  = local.domain
  name    = "@"
  type    = "AAAA"
  content = njalla_server.web.ipv6_address
}

resource "njalla_record" "www" {
  domain  = local.domain
  name    = "www"
  type    = "CNAME"
  content = local.domain
}

# Only Let's Encrypt may issue certificates for the domain.
resource "njalla_record" "caa" {
  domain  = local.domain
  name    = "@"
  type    = "CAA"
  content = "0 issue \"letsencrypt.org\""
}

# Mail, here at Migadu: where it's delivered, and who may send it.
resource "njalla_record" "mx" {
  for_each = local.mx

  domain   = local.domain
  name     = "@"
  type     = "MX"
  content  = each.key
  priority = each.value
}

resource "njalla_record" "spf" {
  domain  = local.domain
  name    = "@"
  type    = "TXT"
  content = "v=spf1 include:spf.migadu.com -all"
}

resource "njalla_record" "dmarc" {
  domain  = local.domain
  name    = "_dmarc"
  type    = "TXT"
  content = "v=DMARC1; p=quarantine"
}

output "ssh" {
  value = "ssh root@${njalla_server.web.ipv4_address}"
}
```

- The records take the server's addresses from `njalla_server.web`, so
  OpenTofu creates the server first, and the records follow if the addresses
  change.
- If the domain already has records on these names, import them first, as in
  [Getting started](getting-started.md#5-bring-in-a-record-you-already-have).
  Otherwise you end up with two of them, or Njalla refuses the new one.
- Your mail provider says which MX, SPF and DKIM records it needs. Migadu, used
  here, asks for more than these.
- Njalla installs the SSH key for root when it installs the server. Creating
  the server can take some minutes, and `tofu output ssh` then shows how to log
  in.

## Changing it later

- **A larger `type`** upgrades the server in place. **A smaller `type` or
  another `os` reinstalls it and deletes everything on its disk.** The plan
  warns about both: see
  [njalla_server](../resources/server.md#changes).
- **Removing the server** takes two steps, because `prevent_destroy` refuses
  it: delete that line first, then run `tofu destroy`.
- **Destroying `njalla_domain_settings`** changes nothing at Njalla. The domain
  keeps its settings.
