# Changelog

## Unreleased

- Njalla's API can be used over Tor: set `endpoint` to its onion service and
  `HTTPS_PROXY` to Tor's SOCKS port. With an onion endpoint and no proxy,
  the provider refuses to start instead of looking the name up in DNS.
- `njalla_record` resource for A, AAAA, ANAME, CAA, CNAME, DS, HTTPS, MX,
  NAPTR, NS, PTR, SRV, SSHFP, SVCB, TLSA and TXT records.
- Import by `<domain>/<type>/<name>`, by `<domain>/<type>/<name>/<content>`
  and by `<domain>/<id>`.
- Trailing dots on host names and quotes around TXT values don't cause diffs.
- An empty record `name` is refused at plan time; use `@` for the domain itself.
- Deleting a record that is already gone no longer fails.
- A record without `ttl` gets Njalla's default of 10800 seconds. The
  provider used to send `ttl = 0` itself.
- Changing a record's `type` edits it in place instead of replacing it, so a
  CNAME can become an A record (or the reverse) without a gap.
- Replacing a CNAME resource with another resource on the same name, or the
  reverse, waits up to 30 seconds for the old record to be deleted instead
  of failing.
- `moved` blocks from Sighery/njalla's `njalla_record_<type>` resources to
  `njalla_record`, with a guide. Records keep their ids and aren't touched.
- `Dynamic` records, for dynamic DNS. Njalla's update key and URL are in the
  sensitive `update_key` and `update_url` attributes, never in `content`.
- `njalla_records` data source: a domain's records, filtered by type and name,
  in the form `njalla_record` stores, with an `import_id` for import blocks.
