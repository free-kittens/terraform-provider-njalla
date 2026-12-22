terraform {
  required_providers {
    njalla = {
      source = "free-kittens/njalla"
    }
  }
}

# The A and AAAA records were both called "apex". As njalla_record they need
# different names.
resource "njalla_record" "a_apex" {
  domain  = "example.com"
  name    = "@"
  type    = "A"
  ttl     = 10800
  content = "192.0.2.10"
}

moved {
  from = njalla_record_a.apex
  to   = njalla_record.a_apex
}

resource "njalla_record" "aaaa_apex" {
  count   = var.ipv6 != "" ? 1 : 0
  domain  = "example.com"
  name    = "@"
  type    = "AAAA"
  ttl     = 10800
  content = var.ipv6
}

moved {
  from = njalla_record_aaaa.apex
  to   = njalla_record.aaaa_apex
}

# One moved block covers every instance of a count or for_each resource.
resource "njalla_record" "mx" {
  for_each = { primary = 10, secondary = 20 }

  domain   = "example.com"
  name     = "@"
  type     = "MX"
  ttl      = 900
  priority = each.value
  content  = "${each.key}.mail.example.com."
}

moved {
  from = njalla_record_mx.apex
  to   = njalla_record.mx
}

# Values stay exactly as they were, quotes included, so the plan is empty.
resource "njalla_record" "spf" {
  domain  = "example.com"
  name    = "@"
  type    = "TXT"
  ttl     = 900
  content = "\"v=spf1 mx -all\""
}

moved {
  from = njalla_record_txt.spf
  to   = njalla_record.spf
}

variable "ipv6" {
  type    = string
  default = ""
}
