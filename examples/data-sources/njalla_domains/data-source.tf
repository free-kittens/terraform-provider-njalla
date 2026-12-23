data "njalla_domains" "all" {}

# The DNS records of every domain the token can see.
data "njalla_records" "all" {
  for_each = toset([for d in data.njalla_domains.all.domains : d.name])

  domain = each.key
}
