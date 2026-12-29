# Changelog

## Unreleased

- `njalla_server` resource: a virtual server, with its name, type, operating
  system image, SSH key, reverse DNS name and autorenew, and its IPv4 and
  IPv6 addresses for DNS records and outputs. Creating one pays for `months`
  from the Njalla wallet, and the plan says so. Changing `os` reinstalls the
  server in place with reset-server, which deletes its data, and the plan
  warns before it does. A larger `type` upgrades the server in place, which
  moves its expiry earlier; a smaller one reinstalls it, because Njalla can
  only downgrade that way, and the plan warns about both. Renewals are left to `autorenew`. Destroying a
  server turns `autorenew` off and then removes it; Njalla keeps a removed
  server in the account until its paid time runs out, and the provider
  treats it as gone. Servers can be imported by id. A private key in
  `ssh_key` is refused.

## 0.4.1 (2026-12-28)

The first release for the Terraform registry with VPNs and API tokens. The
provider itself is the same as in 0.4.0.

- Releases can be published on the Terraform registry: `SHA256SUMS` now
  lists only the zips and the manifest, which is what the registries
  download. The Terraform registry refused v0.3.0 and v0.4.0 because their
  `SHA256SUMS` also listed the SBOMs. Each SBOM now has its own signature
  file instead.

## 0.4.0 (2026-12-28)

VPNs, API tokens and the TLD list. Tested against the real Njalla API with
OpenTofu and Terraform. The `njalla_server` resource moves to v0.5.0.

- `njalla_api_token` resource: API tokens limited by address, domain,
  server, method, record prefix and record type, for example for ACME DNS
  challenges. Njalla drops limits it can't use without an error, which can
  leave a token with no limit at all, so the provider checks what was stored
  and removes or restores a token that would be less limited than planned.
  The key is sensitive, and import takes the token's comment.
- `njalla_vpn` resource: a WireGuard VPN client. Creating one buys it from
  your Njalla wallet, and the plan warns first. With `public_key` set, the
  private key never leaves your device; without it, the sensitive
  `wireguard_config` holds the key Njalla generated. The provider never
  renews a VPN, and `autorenew` defaults to `false`.
- `njalla_tlds` data source: the TLDs you can register at Njalla, with the
  yearly price in euros, the shortest and longest registration, and DNSSEC
  support. TLDs Njalla only keeps for existing domains, such as `.nu`, aren't
  listed.
- Dependencies: `github.com/hashicorp/terraform-plugin-log` 0.11.0.

## 0.3.0 (2026-12-25)

The server types and images Njalla offers, a fix for moving from
Sighery/njalla, and Njalla's error text where it was lost. The
`njalla_server` resource moves to v0.4.0.

- When Njalla sends an error as plain text instead of a code and message,
  as it once did after a slow domain settings change, its text is shown.
  Before, the error was "cannot unmarshal string into Go struct field".
- Each release archive has an SBOM (`.sbom.json`) next to it, covered by
  the signed `SHA256SUMS`.
- Moving from Sighery/njalla no longer fails at random for resources with
  several instances (`count` or `for_each`). OpenTofu can pass the later
  instances under this provider's address once the first has moved, and the
  move now accepts that. The plan failed with "Unable to Move Resource State".
- `njalla_server_types` and `njalla_server_images` data sources: the server
  types and operating system images Njalla offers. Njalla lists names only,
  without sizes or prices.
- Dependencies: `golang.org/x/crypto` 0.52.0, `google.golang.org/grpc` 1.83.2.

## 0.2.0 (2026-12-23)

Domains: settings, DNSSEC records, glue records and email forwards. Tested
against the real Njalla API with OpenTofu and Terraform.

- `njalla_domain` data source: a domain's status, expiry, autorenew, lock,
  mail forwarding and DNSSEC settings. Settings Njalla leaves out for a
  domain are null; whois contacts are not read.
- `njalla_domains` data source: the domains the API token can see.
- `njalla_domain_settings` resource: mail forwarding, DNSSEC, transfer lock
  and name servers of a domain you own. Only the settings you set are
  managed. Destroying it leaves the domain as it is. Name servers are
  write-only, since Njalla doesn't return them. The plan warns before mail
  forwarding is turned on, because that replaces the domain's MX records.
- `njalla_dnssec_record` resource: DS records (or public keys) Njalla sends
  to the registry for a domain with custom name servers. Records Njalla
  would drop without an error are refused at plan time, and a record that
  disappears when the domain goes back to Njalla's name servers is planned
  again instead of failing the refresh.
- `njalla_glue_record` resource: IPv4 and IPv6 addresses for name servers
  inside the domain. Creating one for a name that already has glue fails
  instead of silently replacing it, and names are checked at plan time,
  since Njalla stores them exactly as sent.
- `njalla_email_forward` resource: forwards one address, or every address
  with `*`, to another. Creating one for an address that already has a
  forward fails instead of silently replacing it, and turning mail
  forwarding off, which deletes the forwards, plans them again instead of
  failing the refresh.
- `edit-domain` calls may take up to 3 minutes, since a name server change
  waits for the registry. Other calls keep their 60-second limit.

## 0.1.0 (2026-12-22)

First release: DNS records. Tested against the real Njalla API with
OpenTofu and Terraform.

- `njalla_record` resource for A, AAAA, ANAME, CAA, CNAME, DS, Dynamic,
  HTTPS, MX, NAPTR, NS, PTR, SRV, SSHFP, SVCB, TLSA and TXT records.
- `njalla_records` data source: a domain's records, filtered by type and name,
  in the form `njalla_record` stores, with an `import_id` for import blocks.
- Import by `<domain>/<type>/<name>`, by `<domain>/<type>/<name>/<content>`
  and by `<domain>/<id>`.
- `moved` blocks from Sighery/njalla's `njalla_record_<type>` resources to
  `njalla_record`, with a guide. Records keep their ids and aren't touched.
- Trailing dots on host names and quotes around TXT values don't cause diffs.
- Changing a record's `type` edits it in place instead of replacing it, so a
  CNAME can become an A record (or the reverse) without a gap.
- Replacing a CNAME resource with another resource on the same name, or the
  reverse, waits up to 30 seconds for the old record to be deleted instead
  of failing.
- A record without `ttl` gets Njalla's default of 10800 seconds.
- An empty record `name` is refused at plan time; use `@` for the domain
  itself.
- Deleting a record that is already gone isn't an error.
- `Dynamic` records, for dynamic DNS. Njalla's update key and URL are in the
  sensitive `update_key` and `update_url` attributes, never in `content`.
- Njalla's API can be used over Tor: set `endpoint` to its onion service and
  `HTTPS_PROXY` to Tor's SOCKS port. With an onion endpoint and no proxy,
  the provider refuses to start instead of looking the name up in DNS.
