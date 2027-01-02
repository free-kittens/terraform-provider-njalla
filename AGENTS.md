# terraform-provider-njalla

An OpenTofu provider for [Njalla](https://njal.la), also tested with and
published for Terraform: DNS records, domain settings, servers, VPNs and
API tokens. Public, MPL-2.0, on both registries as
`free-kittens/njalla`.

This project follows the engineering baseline (BL-01 to BL-12) from
[free-kittens/engineering-baseline](https://github.com/free-kittens/engineering-baseline).
The maintainer is accountable for it; the AI helps.

This file is for every AI assistant used here. `CLAUDE.md` only points to it.
[CONTRIBUTING.md](CONTRIBUTING.md) and [RELEASING.md](RELEASING.md) have the
details; this file is what a newcomer would get wrong without them.

## Commands

- Build: `make build`
- Test against the fake API, no account needed: `make test` (OpenTofu),
  `make test-all` (OpenTofu and Terraform). Run `make test-all` before
  every pull request.
- Lint: `gofmt -l .`, `go vet ./...`, `tofu fmt -check -recursive examples`
- Docs: `make docs`, then commit what changes in `docs/`. CI fails if
  `docs/` is out of date. Never edit `docs/` by hand.
- Real API: `make testacc` and `make testacc-terraform`, with
  `NJALLA_API_TOKEN` and `NJALLA_TEST_DOMAIN`. OpenTofu runs need
  `TF_ACC_PROVIDER_HOST=registry.opentofu.org`; Terraform runs must not
  have it set. Only on request: they change a real account.
- Release: see RELEASING.md. The maintainer pushes the signed tag; CI
  builds and signs the release.

## Conventions

- Every change is a pull request from a branch. Never push to `main`.
  Merge only when the maintainer asks for that pull request.
- Titles and commits are Conventional Commits (`feat:`, `fix(server):`,
  `docs:` ...). `feat` bumps the minor version, `fix` the patch; while on
  0.x a breaking change also bumps the minor. CI checks both, and fails
  commits from the maintainer's other identities: commit with the
  repo-local identity.
- New or changed behaviour comes with a test in `internal/provider` that
  runs through the CLI, in the same pull request. If the fake API
  (`internal/njalla/njallatest`) doesn't behave like Njalla, fix the fake
  too.
- Check that a new test can fail: break the code it guards, run it, and put
  the code back from a copy, not with `git checkout`, which also throws
  away uncommitted work.
- Anything a user would notice goes under `## [Unreleased]` in
  `CHANGELOG.md`, in the right Keep a Changelog group: Added, Changed,
  Deprecated, Removed, Fixed or Security.
- Pull request descriptions say what was tested against the fake and the
  real API, and what wasn't.
- GitHub Actions are pinned to a full commit SHA with the version as a
  comment.
- The privacy rules in CONTRIBUTING.md are not optional: no calls except to
  Njalla, nothing secret or user data in logs, secrets marked `Sensitive`,
  a minimal User-Agent, proxies keep working.
- When a release breaks or a fix reaches users late, the README's "When
  something breaks" section says how users are told. Afterwards, write a
  blameless post-mortem in `post-mortems/` from the ones there, with at
  least one test or check so it doesn't happen again, and add the lesson
  below. Say "suspected" for a cause that isn't proven.

## Never

- Read, print or paste a Njalla token, an API token's key, a WireGuard
  configuration or the release signing key. Tokens are read from files
  outside the repo into environment variables, and test output is filtered
  so they don't appear. Check a token works without printing it.
- Use a real domain other than the test domain for tests that write, or
  touch the maintainer's production domains, servers, VPNs or tokens.
  Tests create and delete only resources named `tfacc-...`.
- Run a test or command that costs money (VPNs, servers) without the
  maintainer's go-ahead for that run.
- Put CI secrets or the blocked email pattern anywhere the public can see
  them: this repo's run logs are public, and GitHub prints a step's
  environment, masking only secrets.
- Skip, weaken or delete a failing test or check to make it pass. Say why
  it fails.
- Move or delete a release tag. A published version never changes.
- Name the maintainer's employer, or quote private conversations with
  Njalla, in the repo, issues or pull requests.

## Decisions

- 2026-12-22: OpenTofu first, and every change is also tested with
  Terraform, because OpenTofu is what the maintainer uses and both should
  work.
- 2026-12-22: Plugin Framework and protocol 6, not SDKv2, because HashiCorp
  recommends it for new providers and it tells unset from empty.
- 2026-12-28: no resource pays for anything beyond what creating it costs:
  `autorenew` defaults to `false` and the provider never renews, because a
  plan shouldn't spend money the user didn't see. Registering domains and
  payments are not planned (ROADMAP.md).
- 2026-12-28: `njalla_api_token` compares what Njalla stored with the plan
  after every create and update, and removes or restores the token if a
  limit was dropped, because Njalla silently drops limits it can't use and
  an emptied limit means no limit.
- 2026-12-28: `njalla_api_token`'s `id` is a hash of the key and import
  takes the comment, so the key never shows in plans, logs or import ids.
- 2026-12-28: `SHA256SUMS` lists only the zips and the manifest; SBOMs are
  signed one by one. The Terraform registry refuses a release whose
  `SHA256SUMS` lists files it isn't sent.
- 2026-12-29: the commits check reads the blocked email pattern from a
  repository secret, not a variable or the workflow, so public files and
  logs don't show it.
- 2026-12-29: dependencies built into the provider may only use MIT,
  Apache-2.0, BSD-2/3-Clause, ISC, 0BSD, MPL-2.0, CC0-1.0 or Unlicense
  (the `licenses` check), because those all go with the provider's own
  MPL-2.0 and with publishing binaries on public registries.
- 2026-12-29: releases are built with the `toolchain` in `go.mod`, kept on
  a Go version that still gets security fixes, and `vulncheck` scans main
  and the latest release every day, because Dependabot didn't report the
  44 reachable standard library vulnerabilities in v0.4.1.
- 2027-01-02: one name for one thing before 1.0.0, also where Njalla's API
  says something else: `name` (not `comment`), `ipv4_address` and
  `ipv6_address`, `dnssec`, and `allowed_...` for every token limit. A
  renamed attribute comes with a state upgrade, so nobody's resources are
  recreated.

## Lessons

- 2026-12-25: Njalla sometimes sends `error` as a plain string, not an
  object, so the client accepts both. Njalla's docs and its API don't
  always agree: check behaviour against the real API before relying on it.
- 2026-12-28: `TestDNSSECRecord_GoneAfterNameserverSwitch` can fail when
  Njalla's `edit-domain` is slow ("Setting nameserver failed."). Check the
  test domain is back on Njalla's name servers, then run it again alone.
- 2026-12-28: the Terraform registry refused v0.3.0 and v0.4.0 because of
  the SBOMs in `SHA256SUMS`, which the OpenTofu registry didn't check.
  After a release, check both registries. CI now checks `SHA256SUMS` on
  every pull request ([post-mortem](post-mortems/2026-12-28-terraform-registry-refused-releases.md)).
- 2026-12-29: a repository variable passed through `env` showed in the
  public run log. Anything that must stay private is a secret.
- 2026-12-31: the test domain, an `acceptance` environment variable, was
  in every real-API run log. It is a secret now, and CI fails a workflow
  that reads `vars.`.
- 2026-12-29: v0.4.1 and earlier were built with Go 1.25, after it stopped
  getting security fixes. Dependabot doesn't cover the Go version itself
  ([post-mortem](post-mortems/2026-12-29-releases-built-with-unsupported-go.md)).
