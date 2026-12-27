# A Docker host at irc.example.com: the server, its DNS records and the
# addresses to connect to.
data "njalla_server_images" "all" {}

resource "njalla_server" "irc" {
  name    = "irc"
  type    = "njalla1"
  os      = "debian13"
  ssh_key = file("~/.ssh/id_ed25519.pub")

  months       = 1
  autorenew    = true
  reverse_name = "irc.example.com"

  lifecycle {
    # Destroying the server deletes everything on it.
    prevent_destroy = true

    precondition {
      condition     = contains(data.njalla_server_images.all.images, "debian13")
      error_message = "Njalla no longer offers debian13."
    }
  }
}

resource "njalla_record" "irc_a" {
  domain  = "example.com"
  name    = "irc"
  type    = "A"
  content = njalla_server.irc.ipv4_address
  ttl     = 300
}

resource "njalla_record" "irc_aaaa" {
  domain  = "example.com"
  name    = "irc"
  type    = "AAAA"
  content = njalla_server.irc.ipv6_address
  ttl     = 300
}

output "ssh" {
  value = "ssh root@${njalla_server.irc.ipv4_address}"
}

output "ipv6_address" {
  value = njalla_server.irc.ipv6_address
}
