# Your WireGuard public key, from `wg genkey | tee private.key | wg pubkey`.
# The private key stays on your device.
variable "wireguard_public_key" {
  type = string
}

resource "njalla_vpn" "laptop" {
  name       = "laptop"
  public_key = var.wireguard_public_key
}

# The configuration for wg-quick. Put your private key in its PrivateKey line.
output "laptop_wireguard_config" {
  value     = njalla_vpn.laptop.wireguard_config
  sensitive = true
}
