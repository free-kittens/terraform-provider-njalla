# Releasing

For the maintainer. A release is a signed GitHub release made by
[GoReleaser](https://goreleaser.com) when a `vX.Y.Z` tag is pushed (see
[`.github/workflows/release.yml`](.github/workflows/release.yml)). The
OpenTofu and Terraform registries read releases from GitHub, so there is
nothing to upload anywhere else.

## Once

### 1. A signing key

The registry checks each release's `SHA256SUMS` file against a GPG key it
has on file. Make a key used only for this, RSA so it would also work for
registry.terraform.io (which takes RSA or DSA keys only):

```shell
gpg --quick-generate-key "terraform-provider-njalla releases <you@example.com>" rsa4096 sign 2y
gpg --list-keys --keyid-format long "terraform-provider-njalla releases"
```

Keep a backup of the private key outside GitHub. Extending the expiry keeps
the key; a new key has to be added to the registry again before it signs a
release.

### 2. The `release` environment

The key lives in an environment that only `v*` tags can use, so no branch
or pull request workflow can read it:

```shell
R=free-kittens/terraform-provider-njalla
gh api -X PUT repos/$R/environments/release \
  -F 'deployment_branch_policy[protected_branches]=false' \
  -F 'deployment_branch_policy[custom_branch_policies]=true'
gh api -X POST repos/$R/environments/release/deployment-branch-policies \
  -f name='v*' -f type=tag

gpg --armor --export-secret-keys <KEY ID> | gh secret set GPG_PRIVATE_KEY --env release -R $R
gh secret set GPG_PASSPHRASE --env release -R $R   # prompts for it
```

### 3. Protect the tags

A published version must never change: the registry and every lock file
hold its checksums. A tag ruleset on `refs/tags/v*` that blocks updates and
deletions makes sure of that.

### 4. List the provider in the OpenTofu registry

After the first release, open two issues in
[opentofu/registry](https://github.com/opentofu/registry/issues/new/choose).
They must be made with GitHub's issue forms in the browser: the registry's
automation rejects issues made through the API or `gh`.

- **Submit new Provider**: `free-kittens/terraform-provider-njalla`.
- **Submit new Provider Signing Key**: namespace `free-kittens`, provider
  `njalla`, and the public key from
  `gpg --armor --export <KEY ID>`. `free-kittens` is a user account, so the
  organization membership question doesn't apply.

The registry finds new versions by itself after that.

### 5. List the provider in the Terraform registry

The Terraform registry is managed through
[HCP Terraform](https://app.terraform.io), in an organization of its own
(here `free-kittens`, in a non-EU region: EU organizations can't have public
namespaces).

1. Install HashiCorp's Terraform Cloud GitHub App on the `free-kittens`
   account, limited to this repository. Start from HCP Terraform (Registry →
   Public Namespaces → New Namespace → Add GitHub Account), so it is the
   right app.
2. Claim the `free-kittens` namespace there.
3. In the namespace's Settings, add the public key under GPG Keys
   (`gpg --armor --export <KEY ID>`).
4. Publish → Provider → this repository.

Publishing adds a webhook, so new releases appear by themselves. The
registry wants every file in `SHA256SUMS` to be one it downloads, so
`SHA256SUMS` lists only the zips and the manifest; the SBOMs are signed one
by one instead. It refused v0.3.0 and v0.4.0, from before that change.

## Every release

1. Close the milestone's issues.
2. Run the real-API tests with both tools (`make testacc` and
   `make testacc-terraform`, see [CONTRIBUTING.md](CONTRIBUTING.md)).
3. In a pull request, rename `## [Unreleased]` in `CHANGELOG.md` to the
   version and date, for example `## [0.1.0] - 2026-12-23`, and put a new,
   empty `## [Unreleased]` above it. At the bottom, point `[Unreleased]` at
   the new tag and add a compare link for the version. That section becomes
   the release notes; the workflow stops if there isn't one. Change the
   version in the README, the roadmap, and the guides and their examples
   too, then run `make docs`.
4. After it is merged, tag `main` and push the tag:

   ```shell
   git switch main && git pull --ff-only
   git tag -s v0.1.0 -m "v0.1.0"
   git push origin v0.1.0
   ```

   The workflow refuses a tag that isn't a version or isn't on `main`.
5. Check the release: per platform a zip, an SBOM (`.sbom.json`) and its
   signature (`.sbom.json.sig`), and `SHA256SUMS`, `SHA256SUMS.sig` and
   `manifest.json`. `SHA256SUMS` lists only the zips and the manifest. To
   check the signature:

   ```shell
   gh release download v0.1.0 -R free-kittens/terraform-provider-njalla -p '*SHA256SUMS*' -D /tmp/njalla-check
   gpg --verify /tmp/njalla-check/*_SHA256SUMS.sig /tmp/njalla-check/*_SHA256SUMS
   ```

6. Once both registries list it, try it in an empty folder with
   `tofu init` and `terraform init`. Both should say the provider is signed;
   Terraform calls it "self-signed", which is normal for a community
   provider. The Terraform registry also shows any version it refused, with
   the reason, under Registry → Public Namespaces in HCP Terraform.

## Recovery

Engineering baseline BL-10. Everything about the provider's code is in Git
and on GitHub. What isn't, and what happens when it's lost:

| What | Where it lives | Backup | If it's lost |
|---|---|---|---|
| Release signing key `F19789C379D44BAB` and its passphrase | The maintainer's keyring, and the `release` environment's secrets (which can't be read back) | Encrypted, outside GitHub and off the maintainer's laptop | Releases still work from the environment's copy. Restore the backup before the key needs extending. With no backup either, see [A new signing key](#a-new-signing-key) |
| The key's revocation certificate | The maintainer's keyring (`~/.gnupg/openpgp-revocs.d/`) | With the key's backup | Without it, a leaked key can only be revoked with the key itself |
| Tag signing key (SSH) | The maintainer's machine | None needed | A new key, added to GitHub as a signing key |
| `NJALLA_API_TOKEN` (`acceptance` environment), the test tokens | Njalla, the environment, files outside the repo | None needed | New tokens in Njalla with the same limits (CONTRIBUTING.md) |
| `BLOCKED_EMAIL_PATTERN` (repository secret) | GitHub | The maintainer knows it | `gh secret set BLOCKED_EMAIL_PATTERN` again |
| Repository settings: rulesets `main` and `release tags`, environments `release` and `acceptance` | GitHub | This file | Steps 2 and 3 above. `main` takes pull requests only, squash merges, no bypass, and requires `build`, `docs`, `OpenTofu 1.13.*`, `OpenTofu 1.12.*`, `Terraform 1.17.*`, `check`, `trufflehog` and `licenses` |
| Registry listings | The OpenTofu registry's repository, HCP Terraform | Their own | Steps 4 and 5 above |

The signing key expires on **2028-12-21**. Extend it before then: the
fingerprint stays the same, so nothing changes in the registries. Then set
`GPG_PRIVATE_KEY` in the `release` environment again, and replace the backup.

### Testing the backup

The backup is the key exported as text, with its line breaks. To make one
while the key is still in your keyring, copy it to the clipboard without
showing it, store it, then clear the clipboard:

```shell
gpg --export-secret-keys --armor F19789C379D44BAB | pbcopy   # asks for the passphrase
pbcopy < /dev/null
```

Once a year, and after replacing the backup, check that it restores and
signs. Use a throwaway GnuPG home, so the real keyring isn't touched, and
run every line in the same shell: in another one `GNUPGHOME` is unset and
gpg uses the real keyring. Copy the backup to the clipboard first, with
the copy action of wherever it's kept: selecting hidden text can copy only
the dots that hide it.

```shell
export GNUPGHOME="$(mktemp -d)"
pbpaste > "$GNUPGHOME/backup.asc" && pbcopy < /dev/null
gpg --import "$GNUPGHOME/backup.asc"        # asks for the passphrase
echo test > "$GNUPGHOME/test"
gpg --local-user F19789C379D44BAB --detach-sign "$GNUPGHOME/test"
gpg --verify "$GNUPGHOME/test.sig" "$GNUPGHOME/test"
gpgconf --kill gpg-agent && rm -rf "$GNUPGHOME" && unset GNUPGHOME
```

`no valid OpenPGP data found` means the clipboard didn't hold the key, or
its line breaks were lost. `Good signature from "terraform-provider-njalla
releases ..."` means the backup works. Write the date here.

Last successful test: **2026-12-29**.

### A new signing key

When the key is lost with no backup, or has leaked:

1. Make a new key as in step 1, and back it up and its revocation
   certificate as above.
2. Add its public key to both registries, before the next release: a new
   **Submit new Provider Signing Key** issue in opentofu/registry, and GPG
   Keys in the HCP Terraform namespace's settings. Keep the old public key
   listed, so releases it signed can still be checked, unless it leaked.
3. Set `GPG_PRIVATE_KEY` and `GPG_PASSPHRASE` in the `release` environment.
4. If the old key leaked, revoke it with its revocation certificate, remove
   it from both registries, and say in the changelog and a security
   advisory which releases it signed.
5. Update the key id in this file.

### From a new machine

1. Install Go, OpenTofu, Terraform, `gh` and GnuPG.
2. Clone the repository, and set the repo-local Git identity and an SSH
   signing key for tags.
3. Import the signing key's backup, if this machine will extend the key.
4. Check: `make test-all` passes, and `gpg --list-secret-keys F19789C379D44BAB`
   shows the key.
