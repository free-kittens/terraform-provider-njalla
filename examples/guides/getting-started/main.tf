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
