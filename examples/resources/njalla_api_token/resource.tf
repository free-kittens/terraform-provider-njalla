# A token for an ACME client such as lego: it may only add, remove and list
# TXT records under _acme-challenge on one domain, and only from the machine
# that renews the certificates. acme.sh also needs "get-domain".
resource "njalla_api_token" "acme" {
  name             = "acme for example.com"
  allowed_ips      = ["203.0.113.7"]
  allowed_domains  = ["example.com"]
  allowed_methods  = ["add-record", "remove-record", "list-records"]
  allowed_prefixes = ["_acme-challenge"]
  allowed_types    = ["TXT"]
}

output "acme_token" {
  value     = njalla_api_token.acme.key
  sensitive = true
}
