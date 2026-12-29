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
