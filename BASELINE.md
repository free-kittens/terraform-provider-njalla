# Engineering baseline

Where this repo stands against the
[engineering baseline](https://github.com/free-kittens/engineering-baseline)
(BL-01 to BL-12), so the next check can compare. Practice is the target for
every decision. Lead is noted where it's reached or close.

Last checked: **2026-12-30**, from the repo, its GitHub settings and its
workflow runs.

| | Decision | Level | Evidence | Missing for the next level |
|---|---|---|---|---|
| BL-01 | Code in Git, every change a change request, a person merges | Practice, mostly Lead | `main` ruleset: pull requests only, squash merges, 8 required checks, no bypass. README, LICENSE, SECURITY.md, private vulnerability reporting on | Lead: the AI runs the merge when the maintainer asks for that pull request; Lead has the AI never merge |
| BL-02 | Unit tests, every change request tested before merge | Lead | Tests run through the `tofu` and `terraform` CLIs against a fake API, on every pull request, with OpenTofu 1.12 and 1.13 and Terraform 1.17. Checks required. Fixed bugs get a test. Real-API tests weekly (`acceptance`) | Nothing |
| BL-03 | Everything a build depends on is pinned | Practice | Actions pinned to a full SHA with the version, `go.sum` committed, GoReleaser pinned to an exact version, `toolchain` in `go.mod`. Each release has an SBOM per platform, signed | Lead: signed build provenance for releases |
| BL-04 | Dependencies updated continuously, in small change requests | Practice | Dependabot for `gomod` and `github-actions`, weekly, and security updates on. No update pull requests waiting | Lead: malicious package alerts, if GitHub offers them for Go modules |
| BL-05 | What runs is scanned for vulnerabilities, licenses checked | Practice | `vulncheck`: `govulncheck` on the source and on the latest release's binary every day, and on pull requests that change `go.mod`. A failed run emails the maintainer. `licenses` checks every pull request against an allow list | Lead: results kept over time on a dashboard |
| BL-06 | The history and version numbers say what changed | Practice, mostly Lead | `commits` checks pull request titles and commit messages. Squash merges, `vX.Y.Z` tags protected by the `release tags` ruleset, releases built by CI from a signed tag, CHANGELOG.md in Keep a Changelog format | Lead: commit messages also checked locally before each commit |
| BL-07 | Infrastructure and deployments are code | Not applicable | The repo deploys no infrastructure. A release is built by CI from a tag | Nothing |
| BL-08 | Secrets stay out of the repo, logs and the AI's context | Practice | Signing key and API token in GitHub environment secrets, the blocked email pattern in a repository secret. TruffleHog on every pull request, GitHub secret scanning and push protection on. Tokens marked `Sensitive` and filtered from test output | Lead: secrets caught before the commit is made, and rotation scripted |
| BL-09 | What we create or change, we observe | Not applicable, mostly | A library: nothing runs as a service. The scheduled real-API tests and vulnerability scans are its health checks, and a failure emails the maintainer | Nothing |
| BL-10 | Anything not in Git is backed up, and the way back tried | Practice | RELEASING.md's Recovery section lists what isn't in Git, where it's backed up and how to rebuild it. The signing key backup was restored and signed with on 2026-12-29 | Test the backup again by 2027-12-29 |
| BL-11 | When something breaks, people hear about it and it's written down | Lead | README's "When something breaks". Blameless post-mortems in `post-mortems/`, each with a check in CI, all actions done, and the lessons in AGENTS.md | Nothing |
| BL-12 | Practices and reasons written down where the AI reads them | Practice, partly Lead | AGENTS.md with commands, conventions, rules, decisions with reasons, and lessons. CLAUDE.md points to it. Branch protection and CI enforce the merge, commit and secret rules | Lead: a hook that stops the AI from merging, so the merge rule isn't only written down |

## Changes since the first check

The first check, on 2026-12-29, found these below Practice: BL-05, BL-08,
BL-10, BL-11 and BL-12. They were raised in pull requests #59 to #69.
