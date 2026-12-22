---
page_title: "njalla_records Data Source"
description: |-
  The DNS records of a domain at Njalla, optionally filtered by type and name.
---

# njalla_records (Data Source)

The DNS records of a domain at Njalla, optionally filtered by type and name.

## Example

```hcl
data "njalla_records" "mx" {
  domain = "example.com"
  type   = "MX"
}

output "mail_servers" {
  value = [for r in data.njalla_records.mx.records : r.content]
}
```

## Adopting existing records

The values come back in the same form `njalla_record` stores after an import:
no trailing dot on host names and no quotes around TXT values. Copied into
`njalla_record`, they import with an empty plan. This adopts every MX record
of a domain at once:

```hcl
data "njalla_records" "mx" {
  domain = "example.com"
  type   = "MX"
  name   = "@"
}

locals {
  mx = { for r in data.njalla_records.mx.records : r.id => r }
}

import {
  for_each = local.mx
  to       = njalla_record.mx[each.key]
  id       = each.value.import_id
}

resource "njalla_record" "mx" {
  for_each = local.mx

  domain   = "example.com"
  name     = each.value.name
  type     = "MX"
  content  = each.value.content
  priority = each.value.priority
  ttl      = each.value.ttl
}
```

`for_each` on `import` blocks needs OpenTofu 1.7 or Terraform 1.7 or newer.
Once the plan is empty and applied, you can write the values out as plain
resources and remove the data source and the import blocks.

## Schema

### Required

- `domain` (String) The domain to list records for, for example `example.com`.

### Optional

- `type` (String) Only records of this type, for example `MX`.
- `name` (String) Only records with this name. Use `@` for the domain itself. Case and a trailing dot are ignored.

### Read-only

- `id` (String) The domain.
- `records` (List of Object) The matching records, in the order Njalla returns them:
  - `id` (String) Njalla's id for the record.
  - `import_id` (String) The id to import the record into `njalla_record` with: `<domain>/<id>`.
  - `type` (String)
  - `name` (String)
  - `content` (String) The value, in canonical form.
  - `raw_content` (String) The value exactly as Njalla stores it.
  - `ttl` (Number)
  - `priority` (Number)
  - `weight` (Number)
  - `port` (Number)
  - `target` (String)
  - `ssh_algorithm` (Number)
  - `ssh_type` (Number)
  - `update_key` (String, Sensitive) Dynamic records only: the secret update key. Their `content` and `raw_content` are null, so the key appears only here.
  - `update_url` (String, Sensitive) Dynamic records only: the update URL, which contains the key.
