# Changelog

## Unreleased

- `njalla_record` resource for A, AAAA, ANAME, CAA, CNAME, DS, HTTPS, MX,
  NAPTR, NS, PTR, SRV, SSHFP, SVCB, TLSA and TXT records.
- Import by `<domain>/<type>/<name>`, by `<domain>/<type>/<name>/<content>`
  and by `<domain>/<id>`.
- Trailing dots on host names and quotes around TXT values don't cause diffs.
- An empty record `name` is refused at plan time; use `@` for the domain itself.
- Deleting a record that is already gone no longer fails.
