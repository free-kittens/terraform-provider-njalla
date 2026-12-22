# For OpenTofu before 1.10 or Terraform before 1.8. Forget the old resource
# without deleting the record...
removed {
  from = njalla_record_txt.spf

  lifecycle {
    destroy = false
  }
}

# ...and import it into the new one. The id is the old resource's id in
# state (`tofu state show njalla_record_txt.spf`), after the domain.
import {
  to = njalla_record.spf
  id = "example.com/2975002"
}

# An import stores values without quotes or trailing dots, so write them
# that way here, or the plan edits the record to add them back.
resource "njalla_record" "spf" {
  domain  = "example.com"
  name    = "@"
  type    = "TXT"
  ttl     = 900
  content = "v=spf1 mx -all"
}
