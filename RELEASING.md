# Releasing

For the maintainer. A release is a signed GitHub release made by
[GoReleaser](https://goreleaser.com) when a `vX.Y.Z` tag is pushed (see
[`.github/workflows/release.yml`](.github/workflows/release.yml)). The
OpenTofu registry reads releases from GitHub, so there is nothing to upload
anywhere else.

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

## Every release

1. Close the milestone's issues.
2. Run the real-API tests with both tools (`make testacc` and
   `make testacc-terraform`, see [CONTRIBUTING.md](CONTRIBUTING.md)).
3. In a pull request, rename `## Unreleased` in `CHANGELOG.md` to the version,
   for example `## 0.1.0 (2026-12-23)`. That section becomes the release
   notes; the workflow stops if there isn't one.
4. After it is merged, tag `main` and push the tag:

   ```shell
   git switch main && git pull --ff-only
   git tag -a v0.1.0 -m "v0.1.0"
   git push origin v0.1.0
   ```

   The workflow refuses a tag that isn't a version or isn't on `main`.
5. Check the release: a zip and an SBOM (`.sbom.json`) per platform, `SHA256SUMS`,
   `SHA256SUMS.sig` and `manifest.json`. To check the signature:

   ```shell
   gh release download v0.1.0 -R free-kittens/terraform-provider-njalla -p '*SHA256SUMS*' -D /tmp/njalla-check
   gpg --verify /tmp/njalla-check/*_SHA256SUMS.sig /tmp/njalla-check/*_SHA256SUMS
   ```

6. Once the registry lists it, try it in an empty folder with
   `tofu init` (it should say the provider is signed).
