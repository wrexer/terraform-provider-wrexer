---
page_title: "Wrexer Provider"
subcategory: ""
description: |-
  Manage Wrexer Cloud apps, databases, Firecracker MicroVMs, persistent LVM volumes, Kubernetes clusters, custom domains, SSH keys, and container registries.
---

# Wrexer Provider

Use the Wrexer provider to manage your [Wrexer Cloud](https://wrexer.com) resources declaratively as a platform user.

## Example Usage

```hcl
terraform {
  required_providers {
    wrexer = {
      source  = "wrexer/wrexer"
      version = "~> 0.1"
    }
  }
}

provider "wrexer" {
  # Optional: falls back to WREXER_API_KEY env var and ~/.wrexer/config.json (from `wrexer login`)
}

resource "wrexer_app" "hello" {
  name    = "tf-hello"
  image   = "nginx:alpine"
  port    = 80
  plan_id = "p-tiny"
}

output "url" {
  value = wrexer_app.hello.url
}
```

## Authentication

The provider resolves credentials in this order:

1. `endpoint` / `api_key` attributes in the `provider "wrexer" {}` block.
2. `WREXER_API_URL` / `WREXER_API_KEY` environment variables.
3. `~/.wrexer/config.json` (written by `wrexer login`).
4. Default endpoint: `https://wrexer.com/api`.

## Schema

### Optional

- `api_key` (String, Sensitive) Wrexer API key (`wx_...`).
- `endpoint` (String) Wrexer API base URL. Defaults to `https://wrexer.com/api`.
