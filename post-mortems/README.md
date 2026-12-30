# Post-mortems

Short, blameless write-ups of things that went wrong: what happened, the
cause as far as it's known, what fixed it, and what changed so it doesn't
happen again. Each one ends with at least one change in the repo, such as a
test, a check in CI or a line in [AGENTS.md](../AGENTS.md), because the
next person or AI session to work here won't remember it otherwise.

They're named `YYYY-MM-DD-<name>.md`, by the day it was found, and linked
from the pull request that fixed it. They live here and not in `docs/`,
because `docs/` is generated for the registries.

| Date | What happened |
|---|---|
| 2026-12-28 | [The Terraform registry refused v0.3.0 and v0.4.0](2026-12-28-terraform-registry-refused-releases.md) |
| 2026-12-29 | [Releases built with an unsupported Go version](2026-12-29-releases-built-with-unsupported-go.md) |
