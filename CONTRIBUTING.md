# Contributing

Thanks for helping. Bug reports, questions, docs fixes and code are all
welcome, and you don't need to know Go to help: a clear report of how Njalla's
API behaved is often the most useful thing there is.

## Where to start

- **Found a bug?** [Open a bug report](https://github.com/free-kittens/terraform-provider-njalla/issues/new?template=bug_report.yml).
  Include the provider version, `tofu version` or `terraform version`, the
  configuration (with your token and anything private removed) and the output.
- **Missing something?** Check the [roadmap](ROADMAP.md) first. If it isn't
  there, [ask for it](https://github.com/free-kittens/terraform-provider-njalla/issues/new?template=feature_request.yml).
- **Want to write code?** Issues labelled
  [`good first issue`](https://github.com/free-kittens/terraform-provider-njalla/labels/good%20first%20issue)
  or [`help wanted`](https://github.com/free-kittens/terraform-provider-njalla/labels/help%20wanted)
  are a good start. Say in the issue that you're on it, so two people don't do
  the same work.
- **Found a security problem?** Don't open an issue. See [SECURITY.md](SECURITY.md).
- **A problem with your Njalla account?** That's for
  Njalla's support (via [njal.la](https://njal.la)), not this repo.

## Setting up

You need [Go](https://go.dev/dl/) (the version in `go.mod` or newer) and
[OpenTofu](https://opentofu.org/docs/intro/install/). Terraform is optional.

```sh
git clone https://github.com/free-kittens/terraform-provider-njalla
cd terraform-provider-njalla
make test          # with tofu
make test-all      # with tofu and terraform
```

The tests need no Njalla account. They run the real `tofu` or `terraform`
binary against an in-memory fake of the Njalla API
([internal/njalla/njallatest](internal/njalla/njallatest)).

### Trying your build by hand

Build the provider and point OpenTofu at it with a
[development override](https://opentofu.org/docs/cli/config/config-file/#development-overrides-for-provider-developers):

```sh
go build -o ~/go/bin/terraform-provider-njalla .
```

```hcl
# ~/.tofurc
provider_installation {
  dev_overrides {
    "registry.opentofu.org/free-kittens/njalla" = "/Users/<you>/go/bin"
  }
  direct {}
}
```

Use a domain that holds nothing important.

## Layout

| Path | What |
|---|---|
| `internal/njalla` | Client for Njalla's JSON-RPC API |
| `internal/njalla/njallatest` | Fake API used by the tests |
| `internal/provider` | Provider, resources, data sources and their tests |
| `docs/` | Registry documentation, generated: don't edit by hand |
| `templates/` | The hand-written parts of the docs |
| `examples/` | Examples used in the docs, all valid HCL |
| `scripts/docs.sh` | Generates `docs/` (`make docs`) |

## Making a change

1. Fork the repo (or branch, if you have write access) and create a branch.
2. Make the change, with tests. New behaviour needs a test in
   `internal/provider` that runs through the CLI. If the fake API doesn't do
   what the real one does, fix the fake too.
3. If users will notice the change, update `CHANGELOG.md` (under
   "Unreleased", in the group that fits: Added, Changed, Deprecated,
   Removed, Fixed or Security) and the docs: attribute descriptions live in the schema in
   `internal/provider`, everything else in `templates/` and `examples/`.
   Then run `make docs` and commit what it changes in `docs/`. CI fails if
   `docs/` doesn't match. It reads the schema with `tofu`, so no Terraform binary is downloaded.
4. Run `make test-all`, `gofmt -l .` and `go vet ./...`.
5. Open a pull request. CI tests it with OpenTofu and Terraform and checks the
   commit messages. Pull requests are squash-merged, so the title becomes the
   commit on `main`.

If something depends on how the real API behaves and you've checked it with
`make testacc` on a test domain, say so in the pull request. If you couldn't,
say that too: the maintainer runs the real-API tests before each release.

Tests that buy something only run against the real API when asked: the VPN
test needs `NJALLA_TEST_VPN=1`, and buys one VPN per run. It only removes
VPNs named `tfacc-...`, and fails if any other VPN in the account goes
missing. CI never sets it.

The API token tests need a token of their own in `NJALLA_TEST_API_TOKENS`,
allowed only `add-token`, `edit-token`, `list-tokens` and `remove-token`, and
use it instead of `NJALLA_API_TOKEN`. That token can read every token in the
account, so never put it in CI. The tokens the tests make are limited to
`192.0.2.1` and have a `tfacc-` comment, and only those are removed.

## Privacy rules

Njalla's users care about privacy, and the provider must too. A pull request
that breaks one of these won't be merged:

- **No calls except to the configured Njalla endpoint.** No telemetry,
  analytics, crash reporting or update checks, and no dependency that adds
  them. When you add a dependency, check what it pulls into the provider
  binary: `go list -deps .`
- **Only dependencies with an allowed license.** CI's `licenses` check lists
  them: permissive licenses and MPL-2.0.
- **Never log secrets or user data.** Not the token, not domain names, not
  record contents, not even at debug level. Error messages may name the API
  method that failed, but should only include user data when the user needs it
  to fix the problem.
- **Mark secrets `Sensitive`.** Tokens, keys and anything similar.
- **Keep the User-Agent minimal.** Name and version only.
- **Keep proxies working.** Use the default HTTP transport, or one that still
  reads the proxy environment variables.
- **Pin GitHub Actions to a full commit hash**, with the version as a
  comment: `uses: actions/checkout@<40-character hash> # v7.0.1`. A moved tag
  can't then run new code next to the test token. Dependabot proposes updates.
- **No real data in tests, examples or issues.** Use `example.test`,
  `example.com` and the documentation address ranges (`192.0.2.0/24`,
  `2001:db8::/32`).

## Commit messages

Use [Conventional Commits](https://www.conventionalcommits.org):

```
<type>(<optional scope>): <summary>
```

| Type | For | Version bump |
|---|---|---|
| `feat` | a new resource, attribute or record type | minor |
| `fix` | a bug fix | patch |
| `docs` | documentation only | none |
| `test` | tests only | none |
| `ci` | GitHub workflows | none |
| `build` | Go modules, GoReleaser | none |
| `refactor` | code changes that don't change behaviour | none |
| `chore` | anything else | none |

A breaking change, such as renaming an attribute or changing an import id
format, gets a `!` after the type (`feat!: ...`) and a `BREAKING CHANGE:`
footer that says what users have to change.

Pull request titles follow the same format, because a squash merge uses the
title as the commit message. CI checks both.

## Versions and releases

Releases use [Semantic Versioning](https://semver.org) and are tagged
`vMAJOR.MINOR.PATCH`. Until `v1.0.0`, a breaking change bumps the minor
version (`v0.1.0` → `v0.2.0`) and is listed in the changelog. From `v1.0.0` on,
it bumps the major version. See the [roadmap](ROADMAP.md) for what each
release contains, and [RELEASING.md](RELEASING.md) for how a release is
made.

## Licence

By contributing you agree that your contribution is licensed under the
[MPL-2.0](LICENSE), like the rest of the project.
