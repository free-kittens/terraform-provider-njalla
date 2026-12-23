# The domain's DNS is hosted elsewhere, so Njalla needs to send that host's
# DS record to the registry.
resource "njalla_domain_settings" "example" {
  domain      = "example.com"
  nameservers = ["ns1.example.net", "ns2.example.net"]
}

resource "njalla_dnssec_record" "example" {
  domain      = "example.com"
  algorithm   = 13 # ECDSA P-256 with SHA-256
  digest_type = 2  # SHA-256
  key_tag     = 2371
  digest      = "1f6a8b0c2e3d4f5a6b7c8d9e0f1a2b3c4d5e6f708192a3b4c5d6e7f8091a2b3c"

  # Njalla refuses DNSSEC records until the name servers are custom.
  depends_on = [njalla_domain_settings.example]
}
