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

# Every MX record on the domain itself.
data "njalla_records" "mx" {
  domain = var.domain
  type   = "MX"
  name   = "@"
}

locals {
  mx = { for r in data.njalla_records.mx.records : r.id => r }
}

# Adopt them all. The values are in the form njalla_record stores after an
# import, so the plan is empty.
import {
  for_each = local.mx
  to       = njalla_record.mx[each.key]
  id       = each.value.import_id
}

resource "njalla_record" "mx" {
  for_each = local.mx

  domain   = var.domain
  name     = each.value.name
  type     = "MX"
  content  = each.value.content
  priority = each.value.priority
  ttl      = each.value.ttl
}
