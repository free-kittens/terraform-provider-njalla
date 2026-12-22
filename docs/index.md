---
page_title: "Njalla Provider"
description: |-
  Manage DNS records at Njalla.
---

# Njalla Provider

Manage DNS records at [Njalla](https://njal.la). Works with OpenTofu and Terraform.

## Example

```hcl
provider "njalla" {
  # Read from NJALLA_API_TOKEN if not set here.
}
```

## Schema

### Optional

- `api_token` (String, Sensitive) Njalla API token. Can also be set with the `NJALLA_API_TOKEN` environment variable, which keeps it out of your code.
- `endpoint` (String) API endpoint. Defaults to `https://njal.la/api/1/`. Can also be set with `NJALLA_API_ENDPOINT`. Only useful for testing.
