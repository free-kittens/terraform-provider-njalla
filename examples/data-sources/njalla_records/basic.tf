data "njalla_records" "mx" {
  domain = "example.com"
  type   = "MX"
}

output "mail_servers" {
  value = [for r in data.njalla_records.mx.records : r.content]
}
