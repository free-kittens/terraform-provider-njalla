# example.com runs its own name servers, ns1.example.com and ns2.example.com.
resource "njalla_glue_record" "ns1" {
  domain       = "example.com"
  name         = "ns1"
  ipv4_address = "192.0.2.53"
  ipv6_address = "2001:db8::53"
}

resource "njalla_glue_record" "ns2" {
  domain       = "example.com"
  name         = "ns2"
  ipv4_address = "198.51.100.53"
}

resource "njalla_domain_settings" "example" {
  domain      = "example.com"
  nameservers = ["ns1.example.com", "ns2.example.com"]

  # The name servers are inside the domain, so set their glue first.
  depends_on = [njalla_glue_record.ns1, njalla_glue_record.ns2]
}
