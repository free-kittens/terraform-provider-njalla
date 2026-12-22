# By type and name: no need to find Njalla's id.
import {
  to = njalla_record.mx
  id = "example.com/MX/@"
}

# By type, name and content, when several records share a type and name.
import {
  to = njalla_record.spf
  id = "example.com/TXT/@/v=spf1 -all"
}

# By Njalla's record id.
import {
  to = njalla_record.www
  id = "example.com/12345"
}
