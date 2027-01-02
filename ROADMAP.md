# Roadmap

The goal is to cover everything in the [Njalla API](https://njal.la/api/) that
fits the way OpenTofu works: things you describe once and keep in step.

Each area of the API is one minor release, so it can be used as soon as it
works. `v1.0.0` comes when every area is covered and the schema is stable.
The work for each release is tracked as a
[GitHub milestone](https://github.com/free-kittens/terraform-provider-njalla/milestones).

## Releases

| Version | Area | Contents |
|---|---|---|
| **v0.1.0** | DNS records | `njalla_record` for every record type, import by name, tested against the real API, `moved` blocks and a guide for leaving Sighery/njalla, published to the OpenTofu registry |
| **v0.2.0** | Domains | Domain settings (DNSSEC, lock, nameservers, mail forwarding), DNSSEC records, glue records, email forwards, domain data sources |
| **v0.3.0** | Server catalog | `njalla_server_types` and `njalla_server_images` data sources |
| **v0.4.0** | VPN and API tokens | `njalla_vpn`, `njalla_api_token` (for example a token limited to ACME challenges), `njalla_tlds` |
| **v0.5.0** | Servers | `njalla_server` |
| **v0.6.0** | Names and schema | The last renames and defaults before v1.0.0, and a guide to using the provider without third parties |
| **v1.0.0** | Stable | Complete guides and examples. After this, breaking changes mean v2. |

Before v1.0.0, a breaking change bumps the minor version and is listed in the
[changelog](CHANGELOG.md). Pin a version (`version = "~> 0.6.0"`) until then.

## API coverage

| API methods | Provider | Release |
|---|---|---|
| `list-records`, `add-record`, `edit-record`, `remove-record` | `njalla_record` resource | v0.1.0 |
| `list-records` | `njalla_records` data source | v0.1.0 |
| `get-domain`, `list-domains` | `njalla_domain`, `njalla_domains` data sources | v0.2.0 |
| `edit-domain` | `njalla_domain_settings` resource | v0.2.0 |
| `add-dnssec`, `list-dnssec`, `remove-dnssec` | `njalla_dnssec_record` resource | v0.2.0 |
| `add-glue`, `edit-glue`, `list-glue`, `remove-glue` | `njalla_glue_record` resource | v0.2.0 |
| `add-forward`, `list-forwards`, `remove-forward` | `njalla_email_forward` resource | v0.2.0 |
| `add-server`, `get-server`, `edit-server`, `remove-server`, `reset-server`, `check-task` | `njalla_server` resource | v0.5.0 |
| `list-server-types`, `list-server-images` | `njalla_server_types`, `njalla_server_images` data sources | v0.3.0 |
| `add-vpn`, `get-vpn`, `edit-vpn`, `remove-vpn` | `njalla_vpn` resource | v0.4.0 |
| `add-token`, `edit-token`, `list-tokens`, `remove-token` | `njalla_api_token` resource | v0.4.0 |
| `get-tlds` | `njalla_tlds` data source | v0.4.0 |

## Not planned

These don't fit a tool that plans, applies and destroys, or they move money.
An issue that makes a good case can change that.

| API methods | Why not |
|---|---|
| `register-domain`, `renew-domain`, `find-domains` | Registering costs money and can't be undone by `destroy`. |
| `renew-server`, `renew-vpn`, `add-traffic` | Payments. Set `autorenew` on the resource instead. |
| `add-payment`, `get-payment`, `get-balance`, `list-transactions` | Wallet and payments. |
| `start-server`, `stop-server`, `restart-server` | One-off actions, not state. |
| `import-zone` | A one-off import. Use `import` blocks with `njalla_record` instead. |
| `login`, `logout`, `delete-account`, `list-logs` | Account management. |

## How a release is made

1. Every change reaches `main` through a pull request with a
   [Conventional Commit](CONTRIBUTING.md#commit-messages) title.
2. When a milestone's issues are closed, the acceptance tests run against the
   real API with both OpenTofu and Terraform.
3. The `Unreleased` section of `CHANGELOG.md`, kept in the
   [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) format, becomes
   the version's section.
4. A tag `vX.Y.Z` is pushed. GoReleaser builds, signs and publishes the
   release, and the OpenTofu registry picks it up. The details are in
   [RELEASING.md](RELEASING.md).
