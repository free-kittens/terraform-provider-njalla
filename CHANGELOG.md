# Changelog

What users of the provider will notice, release by release. The format is
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/spec/v2.0.0.html): until 1.0.0, a
breaking change bumps the minor version.

## [Unreleased]

### Added

- Three guides with tested examples: "Getting started", "A domain, a server and
  its DNS", and "A token for ACME certificates".

### Fixed

- The `njalla_api_token` example says that acme.sh also needs `get-domain`.
- The docs say that changes to name servers and glue records may take three
  minutes, not one.

## [0.6.0] - 2027-01-02

### Added

- A guide, "Without third parties", with a tested example: the provider
  installed from a local folder, checked against its signature or built from
  source with no network, no registry, the state kept locally and encrypted,
  and the API over Tor.

### Changed

The last renames before 1.0.0. Change the names in your configuration; the
state is upgraded by itself, and nothing is recreated.

- **Breaking:** `njalla_server`: `autorenew` defaults to `false`, as it does
  for `njalla_vpn`. Before, Njalla's own setting was kept. If a server should
  keep renewing, set `autorenew = true` before you apply: otherwise the plan
  turns it off.
- **Breaking:** `njalla_glue_record`: `address4` and `address6` are now
  `ipv4_address` and `ipv6_address`, as in `njalla_server`.
- **Breaking:** `njalla_api_token`: `comment` is now `name`, and `from` is now
  `allowed_ips`.
- **Breaking:** `njalla_domain` data source: `dnssec_enabled` is now `dnssec`,
  as in `njalla_domain_settings`.
- **Breaking:** `njalla_domain_settings`: `nameservers` is a set, so another
  order is no change. An expression that picks one by index, such as
  `nameservers[0]`, needs `tolist()` around it.

### Removed

- **Breaking:** the `id` of the `njalla_domains`, `njalla_tlds`,
  `njalla_server_types` and `njalla_server_images` data sources, which was
  always the same word.

### Fixed

- Writing a resource's `domain` in another case or with a trailing dot no
  longer replaces the resource.
- The docs say that removing `ttl` from an `njalla_record` keeps the TTL the
  record has, and describe every attribute of the `njalla_records` data
  source.
- `njalla_glue_record`: changes may take three minutes instead of one. When the
  registry was slow, the apply failed although Njalla had added the record, and
  the record was missing from the state.

## [0.5.0] - 2026-12-30

### Added

- `njalla_server` resource: a virtual server, with its name, type, operating
  system image, SSH key, reverse DNS name and autorenew, and its IPv4 and
  IPv6 addresses for DNS records and outputs. Creating one pays for `months`
  from the Njalla wallet, and the plan says so. Changing `os` reinstalls the
  server in place with reset-server, which deletes its data, and the plan
  warns before it does. A larger `type` upgrades the server in place, which
  moves its expiry earlier; a smaller one reinstalls it, because Njalla can
  only downgrade that way, and the plan warns about both. Renewals are left
  to `autorenew`. Destroying a server turns `autorenew` off and then removes
  it; Njalla keeps a removed server in the account until its paid time runs
  out, and the provider treats it as gone. Servers can be imported by id. A
  private key in `ssh_key` is refused.

## [0.4.2] - 2026-12-29

A security release: the provider itself is the same as in 0.4.1, built with
a supported Go and newer `golang.org/x` modules.

### Changed

- Building from source needs Go 1.26 or newer (was 1.25), because
  `golang.org/x/net` 0.65.0 needs it.

### Security

- Releases are built with Go 1.27.5 (`toolchain` in `go.mod`)
  instead of Go 1.25.8, which no longer gets security fixes. `govulncheck`
  found 44 standard library vulnerabilities reachable from the v0.4.1
  binary; with Go 1.27.5 there are none.
- `golang.org/x/net` 0.65.0 (from 0.58.0), fixing vulnerabilities
  the provider's code reaches, and newer `golang.org/x/crypto`, `sys`,
  `text`, `sync`, `mod` and `tools`.

## [0.4.1] - 2026-12-28

The first release for the Terraform registry with VPNs and API tokens. The
provider itself is the same as in 0.4.0.

### Fixed

- Releases can be published on the Terraform registry: `SHA256SUMS` now
  lists only the zips and the manifest, which is what the registries
  download. The Terraform registry refused v0.3.0 and v0.4.0 because their
  `SHA256SUMS` also listed the SBOMs. Each SBOM now has its own signature
  file instead.

## [0.4.0] - 2026-12-28

VPNs, API tokens and the TLD list. Tested against the real Njalla API with
OpenTofu and Terraform. The `njalla_server` resource moves to v0.5.0.

### Added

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

### Changed

- Dependencies: `github.com/hashicorp/terraform-plugin-log` 0.11.0.

## [0.3.0] - 2026-12-25

The server types and images Njalla offers, a fix for moving from
Sighery/njalla, and Njalla's error text where it was lost. The
`njalla_server` resource moves to v0.4.0.

### Added

- Each release archive has an SBOM (`.sbom.json`) next to it, covered by
  the signed `SHA256SUMS`.
- `njalla_server_types` and `njalla_server_images` data sources: the server
  types and operating system images Njalla offers. Njalla lists names only,
  without sizes or prices.

### Changed

- Dependencies: `golang.org/x/crypto` 0.52.0, `google.golang.org/grpc` 1.83.2.

### Fixed

- When Njalla sends an error as plain text instead of a code and message,
  as it once did after a slow domain settings change, its text is shown.
  Before, the error was "cannot unmarshal string into Go struct field".
- Moving from Sighery/njalla no longer fails at random for resources with
  several instances (`count` or `for_each`). OpenTofu can pass the later
  instances under this provider's address once the first has moved, and the
  move now accepts that. The plan failed with "Unable to Move Resource State".

## [0.2.0] - 2026-12-23

Domains: settings, DNSSEC records, glue records and email forwards. Tested
against the real Njalla API with OpenTofu and Terraform.

### Added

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

### Changed

- `edit-domain` calls may take up to 3 minutes, since a name server change
  waits for the registry. Other calls keep their 60-second limit.

## [0.1.0] - 2026-12-22

First release: DNS records. Tested against the real Njalla API with
OpenTofu and Terraform.

### Added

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

[Unreleased]: https://github.com/free-kittens/terraform-provider-njalla/compare/v0.6.0...HEAD
[0.6.0]: https://github.com/free-kittens/terraform-provider-njalla/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/free-kittens/terraform-provider-njalla/compare/v0.4.2...v0.5.0
[0.4.2]: https://github.com/free-kittens/terraform-provider-njalla/compare/v0.4.1...v0.4.2
[0.4.1]: https://github.com/free-kittens/terraform-provider-njalla/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/free-kittens/terraform-provider-njalla/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/free-kittens/terraform-provider-njalla/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/free-kittens/terraform-provider-njalla/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/free-kittens/terraform-provider-njalla/releases/tag/v0.1.0
