# Releases built with an unsupported Go version

- **Date:** 2026-12-29
- **Duration:** every release from v0.1.0 (2026-12-22) to v0.4.1, until
  v0.4.2 on 2026-12-29.
- **Impact:** the provider binaries of v0.1.0 to v0.4.1 were built with Go
  1.25.8, which no longer gets security fixes. In v0.4.1, `govulncheck`
  found 44 standard library and 3 `golang.org/x/net` vulnerabilities that
  the provider's code can reach. Whether any of them could be used against
  the provider wasn't investigated: v0.4.2 fixes them all.

## What happened

All times are UTC.

- **2026-12-22:** v0.1.0 is released. `go.mod` says `go 1.25.8`, and the
  release workflow installs the Go version `go.mod` names.
- Every release up to v0.4.1 (2026-12-28) is built the same way.
  Dependabot updates the modules in `go.mod`, but not the Go version, and
  reports no alerts.
- **2026-12-29, afternoon:** `govulncheck` is run for the first time,
  while setting up vulnerability scanning. It finds the vulnerabilities in
  the v0.4.1 binary, and 6 in the source from `golang.org/x/net`.
- **17:33:** the fix is merged
  ([#62](https://github.com/free-kittens/terraform-provider-njalla/pull/62)).
- **17:45:** v0.4.2 is released, built with Go 1.27.5. `govulncheck` finds
  nothing in its binaries.

## Cause

The `go` line in `go.mod` is the oldest Go version that can build the
provider, but the release workflow also used it as the version to build
with. It was never raised, so the releases kept being built with Go 1.25
after it stopped getting security fixes. Nothing checked the Go version or
scanned the binaries: Dependabot doesn't cover the Go version itself.

## What fixed it

A `toolchain go1.27.5` line in `go.mod`, which CI, releases and source
builds use, and `golang.org/x/net` 0.65.0
([#62](https://github.com/free-kittens/terraform-provider-njalla/pull/62)).
v0.4.2 lists them under `Security` in the changelog.

## What changes

- [x] `govulncheck` scans the source on pull requests that change `go.mod`,
  and both the source and the latest release's binary every day
  ([#64](https://github.com/free-kittens/terraform-provider-njalla/pull/64)).
- [x] A decision and a lesson in [AGENTS.md](../AGENTS.md): build with the
  `toolchain` in `go.mod`, kept on a Go version that still gets security
  fixes.

## What went well

`govulncheck` in binary mode showed exactly what the released files
contained, and the fixed release was out about 15 minutes after the fix
was merged.
