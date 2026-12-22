# Contributing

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

## Versions

Releases use [Semantic Versioning](https://semver.org) and are tagged
`vMAJOR.MINOR.PATCH`, for example `v0.1.0`. Pushing a tag builds and signs the
release.

Until `v1.0.0`, a breaking change bumps the minor version (`v0.1.0` → `v0.2.0`)
and is listed in the changelog. From `v1.0.0` on, it bumps the major version.

## Tests

```sh
make test-all   # fake Njalla API, with tofu and with terraform
```

New behaviour needs a test in `internal/provider` that runs through the CLI.
If it depends on how the real API behaves, check it with `make testacc` on a
test domain and say so in the pull request.
