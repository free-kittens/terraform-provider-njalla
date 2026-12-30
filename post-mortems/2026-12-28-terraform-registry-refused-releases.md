# The Terraform registry refused v0.3.0 and v0.4.0

- **Date:** 2026-12-28
- **Duration:** about 20 minutes after the provider was first listed on the
  Terraform registry, until v0.4.1 was out. v0.3.0 and v0.4.0 can't be
  fixed and are still missing there.
- **Impact:** Terraform registry users never got v0.3.0 or v0.4.0. Right
  after the listing, the newest version there was v0.2.0. The OpenTofu
  registry and the GitHub releases weren't affected.

## What happened

All times are UTC.

- **2026-12-25 09:00:** a release SBOM per platform is added
  ([#42](https://github.com/free-kittens/terraform-provider-njalla/pull/42)).
  GoReleaser lists the SBOMs in `SHA256SUMS` along with the zips.
- **2026-12-25 10:14:** v0.3.0 is released, the first release with SBOMs.
  The OpenTofu registry takes it.
- **2026-12-28 10:08:** v0.4.0 is released. The OpenTofu registry takes it.
- **2026-12-28, around 13:00:** the provider is listed on the Terraform
  registry for the first time. It takes v0.1.0 and v0.2.0, and refuses
  v0.3.0 and v0.4.0 with `missing files in request body`, followed by
  every `.sbom.json` file.
- **13:12:** the fix is merged
  ([#55](https://github.com/free-kittens/terraform-provider-njalla/pull/55)).
- **13:23:** v0.4.1 is released, and the Terraform registry takes it.

## Cause

The Terraform registry wants every file listed in `SHA256SUMS` to be one
it's sent, and it's only sent the zips and the manifest. From v0.3.0 on,
`SHA256SUMS` also listed the SBOMs. The OpenTofu registry doesn't check
this, so the only registry the releases went to took them, and nothing in
CI built the release files before a tag.

## What fixed it

`SHA256SUMS` lists only the zips and the manifest (`checksum.ids` in
`.goreleaser.yml`), and each SBOM gets its own signature instead
([#55](https://github.com/free-kittens/terraform-provider-njalla/pull/55)).
v0.4.1 has the same features as v0.4.0. A published version never changes,
so v0.3.0 and v0.4.0 stay as they are.

## What changes

- [x] `SHA256SUMS` lists only what the registries download
  ([#55](https://github.com/free-kittens/terraform-provider-njalla/pull/55)).
- [x] After a release, check both registries
  ([RELEASING.md](../RELEASING.md), and a lesson in
  [AGENTS.md](../AGENTS.md)).
- [x] CI builds the release files on every pull request and fails if
  `SHA256SUMS` lists anything else, so this is caught before a tag.

## What went well

The registry's error named every file it was missing, so the cause was
clear at once, and the fix was out within half an hour.
