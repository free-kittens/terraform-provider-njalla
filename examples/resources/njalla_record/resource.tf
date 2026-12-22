terraform {
  required_providers {
    njalla = {
      source = "free-kittens/njalla"
    }
  }
}

# The token is read from NJALLA_API_TOKEN.
provider "njalla" {}

variable "domain" {
  type = string
}

resource "njalla_record" "apex" {
  domain  = var.domain
  name    = "@"
  type    = "A"
  content = "192.0.2.10"
  ttl     = 3600
}

resource "njalla_record" "mx" {
  domain   = var.domain
  name     = "@"
  type     = "MX"
  content  = "aspmx1.migadu.com"
  priority = 10
}

resource "njalla_record" "spf" {
  domain  = var.domain
  name    = "@"
  type    = "TXT"
  content = "v=spf1 include:spf.migadu.com -all"
}

# Move an existing record in without knowing Njalla's id.
import {
  to = njalla_record.mx
  id = "${var.domain}/MX/@"
}
