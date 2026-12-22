---
page_title: "Wrexer Provider"
subcategory: ""
description: |-
  Manage Wrexer Cloud apps, databases, Firecracker MicroVMs, persistent LVM volumes, Kubernetes clusters, custom domains, SSH keys, and container registries.
---

# Wrexer Provider

Use the official **Wrexer** provider (`wrexer/wrexer`) to provision and manage your [Wrexer Cloud](https://wrexer.com) infrastructure declaratively as a platform user.

## Quick Start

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
  # Uses WREXER_API_KEY env var or ~/.wrexer/config.json (from `wrexer login`)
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

```bash
export WREXER_API_KEY="wx_..."   # or run: wrexer login
terraform init
terraform plan
terraform apply
```

## Authentication

The provider resolves credentials in this order:

1. `endpoint` / `api_key` attributes in the `provider "wrexer" {}` block.
2. `WREXER_API_URL` / `WREXER_API_KEY` environment variables.
3. `~/.wrexer/config.json` (written by `wrexer login`).
4. Default endpoint: `https://wrexer.com/api`.

Create API keys in **Wrexer Console → Settings → API Keys**.

## Schema

### Optional

- `api_key` (String, Sensitive) Wrexer API key (`wx_...`).
- `endpoint` (String) Wrexer API base URL. Defaults to `https://wrexer.com/api`.

## Remote State Tip

For Terraform running from your laptop or CI (e.g., GitHub Actions), store state locally (default for learning) or use a publicly reachable remote backend like **Cloudflare R2** (free S3-compatible tier), **AWS S3**, or **HCP Terraform**. *(Wrexer's Managed **MinIO S3** has no public port on `:9000` by design, so it cannot be reached by `backend "s3"` from outside your cluster namespace.)*

## More Guides

- **Platform Handbook:** https://github.com/wrexer
- **Provider Source & Examples:** https://github.com/wrexer/terraform-provider-wrexer
- **CLI & MCP Server:** https://www.npmjs.com/package/wrexer
