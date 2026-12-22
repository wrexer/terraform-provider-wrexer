---
page_title: "wrexer_plans Data Source - wrexer"
subcategory: ""
description: |-
  Lists available Wrexer compute, database, MicroVM, and Kubernetes plans.
---

# wrexer_plans (Data Source)

Lists available Wrexer Cloud plans sorted by hourly price (`GET /api/billing/plans`).

## Example Usage

```hcl
data "wrexer_plans" "all" {}

data "wrexer_plans" "apps" {
  runtime = "runc"
}

output "plan_ids" {
  value = [for p in data.wrexer_plans.apps.plans : p.id]
}
```

## Schema

### Optional

- `runtime` (String) Exact runtime filter (for example: `runc`, `kata`, `firecracker`, `vcluster-runc`, `firecracker-k8s`).

### Read-Only

- `plans` (Attributes List) Matching plans sorted by hourly price:
  - `id` (String) Plan identifier (e.g., `p-tiny`, `p-small`, `db-small`, `vm-micro`, `vc-starter`).
  - `name` (String) Human-readable plan name.
  - `cpu` (String) CPU allocation (e.g., `500m`).
  - `memory` (String) Memory allocation (e.g., `512Mi`).
  - `storage` (String) Included storage allocation, if any.
  - `runtime` (String) Underlying runtime class.
  - `price_per_hour` (Number) Hourly price in integer paise (INR × 100).
  - `coming_soon` (Boolean) Whether the plan is currently gated/unavailable.
