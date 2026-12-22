terraform {
  required_providers {
    wrexer = {
      source = "wrexer/wrexer"
    }
  }
}

# Automatically uses WREXER_API_KEY env var or ~/.wrexer/config.json (from `wrexer login`).
provider "wrexer" {}

data "wrexer_plans" "all" {}

data "wrexer_balance" "me" {}

resource "wrexer_app" "hello" {
  name    = "tf-hello"
  image   = "nginx:alpine"
  port    = 80
  plan_id = "p-tiny"
}

output "app_url" {
  value = wrexer_app.hello.url
}

output "balance_inr" {
  value = data.wrexer_balance.me.balance_inr
}
