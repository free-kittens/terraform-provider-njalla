resource "njalla_record" "apex" {
  domain  = "example.com"
  name    = "@"
  type    = "A"
  content = "192.0.2.10"
  ttl     = 3600
}

resource "njalla_record" "www" {
  domain  = "example.com"
  name    = "www"
  type    = "CNAME"
  content = "example.pages.dev"
}

resource "njalla_record" "mx" {
  domain   = "example.com"
  name     = "@"
  type     = "MX"
  content  = "aspmx1.migadu.com"
  priority = 10
}

# TXT values without surrounding quotes.
resource "njalla_record" "spf" {
  domain  = "example.com"
  name    = "@"
  type    = "TXT"
  content = "v=spf1 include:spf.migadu.com -all"
}

resource "njalla_record" "imaps" {
  domain   = "example.com"
  name     = "_imaps._tcp"
  type     = "SRV"
  content  = "imap.migadu.com"
  priority = 0
  weight   = 1
  port     = 993
}
