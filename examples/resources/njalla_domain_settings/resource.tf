resource "njalla_domain_settings" "example" {
  domain = "example.com"
  dnssec = true
  locked = true

  # Leave mail_forwarding and nameservers out to not manage them.
}
