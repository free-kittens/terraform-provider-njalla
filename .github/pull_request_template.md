<!--
The title must be a Conventional Commit, for example
"feat: add njalla_glue_record resource". It becomes the commit message on main.
-->

## What and why

<!-- What changes, and which issue it closes ("Closes #12"). -->

## Checklist

- [ ] Tests in `internal/provider` cover the change (`make test-all` passes)
- [ ] Docs updated with `make docs`, if users will notice
- [ ] `CHANGELOG.md` updated under "Unreleased" (Added, Changed, Fixed ...), if users will notice
- [ ] Breaking change? Title has `!` and the body says what users must change

## Real API

<!-- Pick one. -->

- [ ] Checked with `make testacc` on a test domain
- [ ] Not checked against the real API
- [ ] Doesn't depend on the real API
