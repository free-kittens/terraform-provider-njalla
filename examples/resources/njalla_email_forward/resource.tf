resource "njalla_domain_settings" "example" {
  domain          = "example.com"
  mail_forwarding = true # read the warning on njalla_domain_settings first
}

resource "njalla_email_forward" "info" {
  domain = "example.com"
  from   = "info"
  to     = "me@example.net"

  depends_on = [njalla_domain_settings.example]
}

# Everything else.
resource "njalla_email_forward" "catch_all" {
  domain = "example.com"
  from   = "*"
  to     = "me@example.net"

  depends_on = [njalla_domain_settings.example]
}
