---
page_title: "wrexer_app Resource - wrexer"
subcategory: ""
description: |-
  Manages a Wrexer Container App including updates, resizing, HPA autoscaling, subdomain aliases, and database linking.
---

# wrexer_app (Resource)

Manages a Wrexer Container App. Orchestrates creation, rolling image/env/replica updates, plan resizing, Kubernetes HPA autoscaling, free `*.wrexer.com` aliases, and database linking.

## Example Usage

```hcl
resource "wrexer_app" "api" {
  name     = "shop-api"
  image    = "ghcr.io/you/shop-api:1.0.0"
  port     = 3000
  plan_id  = "p-small"
  replicas = 2
  alias    = "my-shop-api"

  connected_database_id = wrexer_database.main.id

  autoscale {
    min_replicas = 2
    max_replicas = 5
    cpu_target   = 70
  }

  env = {
    NODE_ENV = "production"
  }
}

output "api_url" {
  value = wrexer_app.api.alias_url
}
```

## Schema

### Required

- `name` (String) Unique app name in your account. **Changing this forces replacement.**
- `image` (String) Container image reference (e.g., `nginx:alpine`, `ghcr.io/org/api:sha-abc1234`).

### Optional

- `port` (Number) Container HTTP port (`1–65535`). Auto-detected from the image when omitted.
- `plan_id` (String) Compute plan ID (e.g., `p-tiny`, `p-small`, `p-basic`, `p-medium`). Defaults to `p-small`. Resized in-place.
- `replicas` (Number) Pod replica count (`1–10`). Defaults to `1`. Forced to `1` on `p-tiny`.
- `env` (Map of String) Environment variables injected into the container. Redacted secret values (`••••••••`) preserve prior state; backend-injected `DATABASE_URL`/`S3_*` vars are ignored when `connected_database_id` is set.
- `command` (List of String) Optional container entrypoint command override.
- `args` (List of String) Optional container command arguments override.
- `loopback_bind` (Boolean) Enable the Nginx loopback proxy sidecar for apps that bind to `127.0.0.1`. Defaults to `false`.
- `alias` (String) Optional free `*.wrexer.com` subdomain alias (mutually exclusive with attaching a custom domain).
- `connected_database_id` (String) Optional `wrexer_database` ID to link via `POST /api/apps/:id/connect-db`.
- `autoscale` (Block Single) Optional Kubernetes HPA configuration (paid plans only):
  - `min_replicas` (Number, Required) Minimum replicas (`1–10`).
  - `max_replicas` (Number, Required) Maximum replicas (`min_replicas–10`).
  - `cpu_target` (Number, Optional) Target CPU utilization `%` (`20–90`). Defaults to `70`.

### Read-Only

- `id` (String) App UUID.
- `url` (String) Default public HTTPS URL assigned by Wrexer.
- `alias_url` (String) Public alias URL when `alias` is set.
- `status` (String) Live app status from Wrexer/Kubernetes.
- `internal_dns` (String) Private cluster DNS name for service-to-service calls.

## Notes

- Apps must be `running` for rolling updates (`image`, `port`, `env`, `command`, `args`, `replicas`).
- To unlink `connected_database_id` after linking, remove the injected `DATABASE_URL` (or `S3_*`) env var in the Wrexer UI or replace the app.

## Import

```bash
terraform import wrexer_app.api <app-uuid>
```
