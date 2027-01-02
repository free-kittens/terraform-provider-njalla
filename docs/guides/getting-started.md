---
page_title: "Getting started"
subcategory: ""
description: |-
  From nothing to a DNS record at Njalla managed with OpenTofu, then bringing in the records you already have.
---

# Getting started

This guide adds one DNS record to a domain you have at Njalla, changes it,
and then brings in a record that is already there. It costs nothing and
touches nothing else in your account.

You need:

- A domain in your Njalla account. Replace `example.com` with it throughout.
- [OpenTofu](https://opentofu.org/docs/intro/install/). With Terraform,
  write `terraform` where this guide says `tofu`.

## 1. Create a token

Create an API token in the Njalla panel's settings. Give it no more than
this guide needs:

- **Domains:** only your domain.
- **API methods:** `list-records`, `add-record`, `edit-record` and
  `remove-record`.

Check the limits in the panel after saving: Njalla leaves out an entry it
doesn't recognise without an error, and a limit with no entries is no limit.

The provider reads the token from `NJALLA_API_TOKEN`, which keeps it out of
your code. This asks for it without showing it or saving it in your shell
history:

```shell
read -rs NJALLA_API_TOKEN && export NJALLA_API_TOKEN
```

In PowerShell 7:

```powershell
$env:NJALLA_API_TOKEN = Read-Host -MaskInput
```

## 2. Write the configuration

In an empty folder, save this as `main.tf`:

```terraform
terraform {
  required_providers {
    njalla = {
      source  = "free-kittens/njalla"
      version = "~> 0.6.0"
    }
  }
}

# The token is read from NJALLA_API_TOKEN.
provider "njalla" {}

resource "njalla_record" "hello" {
  domain  = "example.com"
  name    = "hello"
  type    = "TXT"
  content = "managed with OpenTofu"
  ttl     = 3600
}
```

`name` is the part before your domain, and `@` means the domain itself.

## 3. Plan and apply

```shell
tofu init
tofu plan
```

`init` downloads the provider. `plan` shows what would change, and changes
nothing. It should end with:

```text
Plan: 1 to add, 0 to change, 0 to destroy.
```

Then make the change, and answer `yes`:

```shell
tofu apply
```

The record is now in the Njalla panel too. Running `tofu plan` again says
there is nothing to do.

## 4. Change it

Change `content` in `main.tf` and run `tofu apply`. The plan says
`0 to add, 1 to change, 0 to destroy`: the record is edited in place and keeps
its id.

If someone changes the record in the Njalla panel, the next plan shows the
difference and would change it back to what your configuration says.

## 5. Bring in a record you already have

OpenTofu only manages what is in its configuration. Other records on the
domain are left alone until you import them. For a domain with an MX record,
save this as `import.tf`, with the values the record has now:

```terraform
# The MX record that is already at Njalla, found by type and name.
import {
  to = njalla_record.mx
  id = "example.com/MX/@"
}

resource "njalla_record" "mx" {
  domain   = "example.com"
  name     = "@"
  type     = "MX"
  content  = "mail.example.com"
  priority = 10
  ttl      = 3600
}
```

```shell
tofu plan
```

This should say `1 to import, 0 to add, 0 to change, 0 to destroy`. If it
wants to change something, your configuration differs from the record at
Njalla: correct it until the plan only imports, then run `tofu apply`. After
that you can delete the `import` block.

To bring in a whole domain at once, see
[Adopting existing records](../data-sources/records.md#adopting-existing-records).

## Good to know

- **The state holds your records.** OpenTofu keeps what it manages in
  `terraform.tfstate`. Don't commit that file to Git, and back it up. OpenTofu
  can [encrypt it](https://opentofu.org/docs/language/state/encryption/).
- **`tofu destroy` deletes** every record in the configuration, imported ones
  included.
- **Pin the version**, as `version` does above. Until 1.0.0, a minor version
  can have breaking changes, which the
  [changelog](https://github.com/free-kittens/terraform-provider-njalla/blob/main/CHANGELOG.md)
  lists.

## Next

- [A domain, a server and its DNS](complete-setup.md) puts the resources
  together.
- [A token for ACME certificates](acme-token.md) makes a token that can do one
  job only.
- [Moving from Sighery/njalla](moving-from-sighery.md) takes over records from
  the older provider.
- [Without third parties](without-third-parties.md) uses no registry, and the
  API over Tor.
