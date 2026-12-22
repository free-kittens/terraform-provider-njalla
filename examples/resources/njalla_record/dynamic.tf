resource "njalla_record" "home" {
  domain = "example.com"
  name   = "home"
  type   = "Dynamic"
}

output "home_update_url" {
  value     = njalla_record.home.update_url
  sensitive = true
}
