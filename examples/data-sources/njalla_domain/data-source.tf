data "njalla_domain" "example" {
  name = "example.com"
}

# Warn on every plan when the domain runs out within 30 days and Njalla
# won't renew it.
check "renewal" {
  assert {
    condition = (
      data.njalla_domain.example.autorenew ||
      timecmp(data.njalla_domain.example.expiry, timeadd(plantimestamp(), "720h")) > 0
    )
    error_message = "example.com expires ${data.njalla_domain.example.expiry} and won't be renewed automatically."
  }
}
