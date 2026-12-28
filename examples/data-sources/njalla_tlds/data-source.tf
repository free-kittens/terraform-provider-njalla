data "njalla_tlds" "all" {}

# The yearly price of a .fyi domain.
output "fyi_price" {
  value = "${data.njalla_tlds.all.tlds["fyi"].price} € per year"
}

# TLDs where Njalla supports DNSSEC.
output "dnssec_tlds" {
  value = sort([for name, tld in data.njalla_tlds.all.tlds : name if tld.dnssec])
}
