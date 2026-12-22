terraform {
  required_providers {
    njalla = {
      source = "free-kittens/njalla"
    }
  }
}

provider "njalla" {
  # Read from NJALLA_API_TOKEN when not set here, which keeps the token out
  # of your code.
}
