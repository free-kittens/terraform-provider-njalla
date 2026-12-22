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
| Dynamic | | `ttl` |

Setting an attribute a type doesn't have is an error at plan time.

## Dynamic DNS

A `Dynamic` record points a name at whatever address calls its update URL,
for a home connection without a fixed IP. Njalla makes the secret key itself,
so the record takes only a name and, optionally, a TTL:

```hcl
resource "njalla_record" "home" {
  domain = "example.com"
  name   = "home"
  type   = "Dynamic"
}

output "home_update_url" {
  value     = njalla_record.home.update_url
  sensitive = true
}
```

`tofu output -raw home_update_url` prints the URL for your router or a client
such as ddclient. It ends in `&auto`, which uses the caller's address; replacing that with
`&a=<IPv4>` sets a given address instead.

- The key is kept when you rename the record or change its TTL. The URL
  contains the name, so a rename changes the URL.
- Changing an existing record into `Dynamic` replaces it, because Njalla only
  makes Dynamic records new. The new record gets a new key. Changing a
  Dynamic record into another type edits it in place.
- `update_key` and `update_url` are marked sensitive, so they aren't shown in
  plans or output, but they are stored in state. Anyone who can read the
  state can point the name anywhere. Keep state private, for example with
  [OpenTofu's state encryption](https://opentofu.org/docs/language/state/encryption/).
- The addresses the record currently points to aren't in state: they would
  record your home IP and change on every update. Njalla's API lists them as
  `current_ips`.

## Schema

### Required

- `domain` (String) The domain the record belongs to. Changing it creates a new record.
- `name` (String) Name relative to the domain. Use `@` for the domain itself; an empty name is refused.
- `type` (String) Record type. Changing it edits the record in place and keeps its id, so a CNAME can become an A record without the name ever being empty. Changing a record into `Dynamic` replaces it.

### Optional

- `content` (String) The record's value. Not used by Dynamic, HTTPS and SVCB. Write TXT values without surrounding quotes. Host names may have a trailing dot or not; values that mean the same to DNS are treated as equal.
- `ttl` (Number) Time to live in seconds. Any value is accepted. When it is not set, Njalla uses 10800 (3 hours).
- `priority` (Number)
- `weight` (Number)
- `port` (Number)
- `target` (String)
- `ssh_algorithm` (Number) 1 RSA, 2 DSA, 3 ECDSA, 4 Ed25519, 5 XMSS.
- `ssh_type` (Number) 1 SHA-1, 2 SHA-256.

### Read-only

- `id` (String) Njalla's id for the record.
- `update_key` (String, Sensitive) Dynamic records only: the secret key Njalla made for updating the record. Stored in state.
- `update_url` (String, Sensitive) Dynamic records only: the URL that sets the record to the caller's address. Contains the key and the name. Stored in state.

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
