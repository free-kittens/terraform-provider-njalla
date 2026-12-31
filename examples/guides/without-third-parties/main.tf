terraform {
  required_providers {
    njalla = {
      source = "free-kittens/njalla"
      # Exactly the version in your mirror, the one you checked.
      version = "0.5.0"
    }
  }

  # The state stays in terraform.tfstate next to this file (the local
  # backend), encrypted with a key made from a passphrase. Plans saved with
  # -out are encrypted too. Without the passphrase, neither can be read.
  encryption {
    key_provider "pbkdf2" "passphrase" {
      passphrase = var.state_passphrase
    }
    method "aes_gcm" "default" {
      keys = key_provider.pbkdf2.passphrase
    }
    state {
      method   = method.aes_gcm.default
      enforced = true
    }
    plan {
      method   = method.aes_gcm.default
      enforced = true
    }
  }
}

# At least 16 characters. Set it with TF_VAR_state_passphrase, never in a file.
variable "state_passphrase" {
  type      = string
  sensitive = true
}

# Njalla's API over Tor, through HTTPS_PROXY.
provider "njalla" {
  endpoint = "https://njallalafimoej5i4eg7vlnqjvmb6zhdh27qxcatdn647jtwwwui3nad.onion/api/1/"
}

resource "njalla_record" "www" {
  domain  = "example.com"
  name    = "www"
  type    = "A"
  content = "192.0.2.10"
}
