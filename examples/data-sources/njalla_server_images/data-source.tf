data "njalla_server_images" "all" {}

variable "image" {
  type    = string
  default = "debian13"
}

# Warn when Njalla no longer offers the chosen image.
check "image_offered" {
  assert {
    condition     = contains(data.njalla_server_images.all.images, var.image)
    error_message = "Njalla doesn't offer ${var.image}: choose one of ${join(", ", data.njalla_server_images.all.images)}."
  }
}
