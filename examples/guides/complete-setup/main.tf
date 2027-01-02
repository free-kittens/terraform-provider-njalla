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
