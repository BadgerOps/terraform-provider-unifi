# Configure the UniFi provider with an integration API endpoint and API key.
terraform {
  required_providers {
    unifi = {
      source  = "badgerops/unifi"
      version = "0.7.0"
    }
  }
}

provider "unifi" {
  api_url        = "https://unifi.example.com"
  api_key        = "replace-me"
  allow_insecure = false

  # Raise this when the controller reprovisions devices mid-apply and requests
  # time out. Defaults to 30 seconds per HTTP attempt.
  # request_timeout_seconds = 300

  # Optional retry settings for transient controller errors and rate limits.
  # max_retries            = 4
  # retry_min_wait_seconds = 1
  # retry_max_wait_seconds = 30
}
