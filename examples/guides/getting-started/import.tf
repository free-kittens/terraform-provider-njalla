# The MX record that is already at Njalla, found by type and name.
import {
  to = njalla_record.mx
  id = "example.com/MX/@"
}

resource "njalla_record" "mx" {
  domain   = "example.com"
  name     = "@"
  type     = "MX"
  content  = "mail.example.com"
  priority = 10
  ttl      = 3600
}
