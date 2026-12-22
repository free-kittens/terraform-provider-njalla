---
page_title: "Moving from Sighery/njalla"
subcategory: ""
description: |-
  Move records managed with Sighery/njalla to njalla_record without touching them at Njalla.
---

# Moving from Sighery/njalla

[Sighery/njalla](https://github.com/Sighery/terraform-provider-njalla) has one
resource per record type: `njalla_record_a`, `njalla_record_mx` and so on.
This provider has a single `njalla_record` with a `type` attribute, and can
take over the old resources with `moved` blocks. The records at Njalla are
not changed, keep their ids, and DNS never sees a difference.

You need OpenTofu 1.10 or newer, or Terraform 1.8 or newer. With older
versions, see [Without moved blocks](#without-moved-blocks).

## 1. Start from a clean plan

With the old provider still in place, `tofu plan` (or `terraform plan`) should
show no changes. Then keep a copy of the state:

```shell
tofu state pull > before-njalla-move.tfstate
```

## 2. Rewrite the configuration

Starting from this:

```terraform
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
```

- Change the provider's `source` to `free-kittens/njalla`. The local name
  stays `njalla`, and so does `NJALLA_API_TOKEN`.
- Turn every `njalla_record_<type>` block into `njalla_record` and add `type`
  in upper case: `njalla_record_cname` becomes `type = "CNAME"`.
- Give each resource a name that is unique among `njalla_record` blocks. Old
  resources of different types could share a name, like the A and AAAA
  `apex` records here.
- Add a `moved` block from the old address to the new one. One block per
  resource covers all of its `count` or `for_each` instances.
- Keep every value as it was. A quoted TXT value or a trailing dot that is in
  state stays, so the plan is empty. You can tidy them up afterwards.

```terraform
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
```

The attributes keep their names. What changes:

| Sighery/njalla | njalla_record |
|---|---|
| `njalla_record_a`, `_aaaa`, `_caa`, `_cname`, `_mx`, `_naptr`, `_ns`, `_ptr`, `_tlsa`, `_txt` | `njalla_record` with `type` |
| `ttl` required, one of 60, 300, 900, 3600, 10800, 21600, 86400 | `ttl` optional, any value; Njalla uses 10800 when it isn't set |
| `name` defaults to `@` | `name` is required; use `@` for the domain itself |
| `domain:id` import ids | `domain/id`, `domain/type/name` or `domain/type/name/content` |
| no SRV, SSHFP, HTTPS, SVCB, DS, ANAME or Dynamic | all of these |

## 3. Plan and apply

```shell
tofu init -upgrade
tofu plan
```

`init` installs this provider. It keeps the old one too, because the state
still refers to it: OpenTofu and Terraform read the old provider's schema to
read the old state during the move. The old provider isn't asked to change
anything.

The plan should list each resource as moved, and nothing else:

```text
  # njalla_record_txt.spf has moved to njalla_record.spf
    resource "njalla_record" "spf" {
        id      = "2975002"
        name    = "@"
        # (4 unchanged attributes hidden)
    }

Plan: 0 to add, 0 to change, 0 to destroy.
```

If it plans to add, change or destroy anything, stop: a value in the new
configuration differs from the one at Njalla. Fix the configuration until the
plan only moves. Then apply:

```shell
tofu apply
```

After the apply, nothing in the state refers to Sighery/njalla any more.

## 4. Afterwards

- The `moved` blocks have done their work once every state that uses this
  configuration has been applied. You can then delete them.
- TXT values can lose their quotes and host names their trailing dots. That
  is one in-place edit per record; DNS serves the same values.
- Switching a name between a CNAME and an A record now works, see
  [njalla_record](../resources/record.md#changing-a-cname-into-an-a-record).

## Without moved blocks

On OpenTofu before 1.10 or Terraform before 1.8, forget each old resource with
a `removed` block and import it into the new one. That needs OpenTofu or
Terraform 1.7, and the record's id from state, for example with
`tofu state show njalla_record_txt.spf`.

```terraform
# For OpenTofu before 1.10 or Terraform before 1.8. Forget the old resource
# without deleting the record...
removed {
  from = njalla_record_txt.spf

  lifecycle {
    destroy = false
  }
}

# ...and import it into the new one. The id is the old resource's id in
# state (`tofu state show njalla_record_txt.spf`), after the domain.
import {
  to = njalla_record.spf
  id = "example.com/2975002"
}

# An import stores values without quotes or trailing dots, so write them
# that way here, or the plan edits the record to add them back.
resource "njalla_record" "spf" {
  domain  = "example.com"
  name    = "@"
  type    = "TXT"
  ttl     = 900
  content = "v=spf1 mx -all"
}
```

The plan should import each record and forget each old resource, and change
nothing else: `Plan: 1 to import, 0 to add, 0 to change, 0 to destroy`
(OpenTofu adds `1 to forget`).
