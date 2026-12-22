---
page_title: "wrexer_registry Resource - wrexer"
subcategory: ""
description: |-
  Manages container registry credentials for pulling private images.
---

# wrexer_registry (Resource)

Stores container registry credentials (Docker Hub, GHCR, GitLab, or custom) synced automatically to your private Kubernetes namespace for pulling private images.

## Example Usage

```hcl
variable "ghcr_token" {
  type      = string
  sensitive = true
}

resource "wrexer_registry" "ghcr" {
  label    = "GHCR Prod"
  host     = "ghcr.io"
  username = "your-github-username"
  token    = var.ghcr_token
}
```

## Schema

### Required

- `label` (String) Friendly label. **Changing this forces replacement.**
- `username` (String) Registry username. **Changing this forces replacement.**
- `token` (String, Sensitive) Registry access token/password (write-only; not returned by the API). **Changing this forces replacement.**

### Optional

- `host` (String) Registry host (e.g., `docker.io`, `ghcr.io`, `registry.gitlab.com`). Defaults to `docker.io`. **Changing this forces replacement.**

### Read-Only

- `id` (String) Registry credential ID.
- `created_at` (String) Creation timestamp.

## Import

```bash
terraform import wrexer_registry.ghcr <registry-id>
```
