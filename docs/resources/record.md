---
page_title: "njalla_record Resource"
description: |-
  A DNS record in a domain at Njalla.
---

# njalla_record (Resource)

A DNS record in a domain at Njalla.

## Example

```hcl
resource "njalla_record" "www" {
  domain  = "example.com"
  name    = "www"
  type    = "CNAME"
  content = "example.pages.dev"
  ttl     = 3600
}

resource "njalla_record" "imaps" {
  domain   = "example.com"
  name     = "_imaps._tcp"
  type     = "SRV"
  content  = "imap.migadu.com"
  priority = 0
  weight   = 1
  port     = 993
}
```

## Attributes by record type

| Type | Needs | Can also have |
|---|---|---|
| A, AAAA, ANAME, CAA, CNAME, DS, NAPTR, NS, PTR, TLSA, TXT | `content` | `ttl` |
| MX | `content`, `priority` | `ttl` |
| SRV | `content` (the target host), `priority`, `weight`, `port` | `ttl` |
| SSHFP | `content`, `ssh_algorithm`, `ssh_type` | `ttl` |
| HTTPS, SVCB | `priority`, `target` | |

Setting an attribute a type doesn't have is an error at plan time.

## Schema

### Required

- `domain` (String) The domain the record belongs to. Changing it creates a new record.
- `name` (String) Name relative to the domain. Use `@` for the domain itself; an empty name is refused.
- `type` (String) Record type. Changing it edits the record in place and keeps its id, so a CNAME can become an A record without the name ever being empty.

### Optional

- `content` (String) The record's value. Write TXT values without surrounding quotes. Host names may have a trailing dot or not; values that mean the same to DNS are treated as equal.
- `ttl` (Number) Time to live in seconds. Any value is accepted. When it is not set, Njalla stores 0.
- `priority` (Number)
- `weight` (Number)
- `port` (Number)
- `target` (String)
- `ssh_algorithm` (Number) 1 RSA, 2 DSA, 3 ECDSA, 4 Ed25519, 5 XMSS.
- `ssh_type` (Number) 1 SHA-1, 2 SHA-256.

### Read-only

- `id` (String) Njalla's id for the record.

## Import

Any of these:

```hcl
import {
  to = njalla_record.mx
  id = "example.com/MX/@"                        # type and name
}

import {
  to = njalla_record.spf
  id = "example.com/TXT/@/v=spf1 -all"           # type, name and content
}

import {
  to = njalla_record.www
  id = "example.com/12345"                       # Njalla's record id
}
```

Or on the command line: `tofu import njalla_record.mx example.com/MX/@`.
