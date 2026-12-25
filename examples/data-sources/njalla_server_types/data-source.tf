data "njalla_server_types" "all" {}

variable "server_type" {
  type    = string
  default = "njalla1"
}

# Warn when Njalla no longer offers the chosen type.
check "server_type_offered" {
  assert {
    condition     = contains(data.njalla_server_types.all.types, var.server_type)
    error_message = "Njalla doesn't offer ${var.server_type}: choose one of ${join(", ", data.njalla_server_types.all.types)}."
  }
}
