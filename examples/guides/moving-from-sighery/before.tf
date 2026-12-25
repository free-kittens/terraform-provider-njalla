terraform {
  required_providers {
    njalla = {
      source  = "Sighery/njalla"
      version = "0.10.0"
    }
  }
}

resource "njalla_record_a" "apex" {
  domain  = "example.com"
  name    = "@"
  ttl     = 10800
  content = "192.0.2.10"
}

resource "njalla_record_aaaa" "apex" {
  count   = var.ipv6 != "" ? 1 : 0
  domain  = "example.com"
  name    = "@"
  ttl     = 10800
  content = var.ipv6
}

resource "njalla_record_mx" "apex" {
  for_each = { primary = 10, secondary = 20 }

  domain   = "example.com"
  name     = "@"
  ttl      = 900
  priority = each.value
  content  = "${each.key}.mail.example.com."
}

resource "njalla_record_txt" "spf" {
  domain  = "example.com"
  name    = "@"
  ttl     = 900
  content = "\"v=spf1 mx -all\""
}

variable "ipv6" {
  type    = string
  default = ""
}
