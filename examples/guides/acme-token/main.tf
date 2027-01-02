terraform {
  required_providers {
    njalla = {
      source  = "free-kittens/njalla"
      version = "~> 0.6.0"
    }
  }
}

# The token is read from NJALLA_API_TOKEN. It manages other tokens, so it is
# as powerful as your Njalla password: see the guide.
provider "njalla" {}

resource "njalla_api_token" "acme" {
  name = "acme for example.com"

  # Only from the machine that renews the certificates.
  allowed_ips = ["203.0.113.7"]

  # Only TXT records under _acme-challenge, on one domain.
  allowed_domains  = ["example.com"]
  allowed_prefixes = ["_acme-challenge"]
  allowed_types    = ["TXT"]

  # What lego calls. acme.sh also needs "get-domain".
  allowed_methods = ["add-record", "remove-record", "list-records"]
}

output "acme_token" {
  value     = njalla_api_token.acme.key
  sensitive = true
}
