# Terraform Provider for Wrexer Cloud

Manage Wrexer Cloud resources declaratively as a **platform user** using Terraform (or OpenTofu) — no Terraform Registry publishing required.

## Prerequisites
- **Go 1.22+**
- **Terraform 1.6+** (or OpenTofu)
- A Wrexer API key (`wx_...`), either via:
  - `wrexer login` (writes `~/.wrexer/config.json`, auto-detected by this provider), or
  - `export WREXER_API_KEY="wx_..."`, or
  - `api_key` in the `provider "wrexer" {}` block.

## Usage (Terraform Registry)

Published on the Terraform Registry at [registry.terraform.io/providers/wrexer/wrexer/latest](https://registry.terraform.io/providers/wrexer/wrexer/latest):

```hcl
terraform {
  required_providers {
    wrexer = {
      source  = "wrexer/wrexer"
      version = "~> 0.1"
    }
  }
}

provider "wrexer" {}
```

## Build & Local Setup (No Publishing Needed)

```bash
cd terraform-provider-wrexer
make tidy
make install-dev
```

`make install-dev` builds `./terraform-provider-wrexer` and writes `~/.terraformrc`:

```hcl
provider_installation {
  dev_overrides {
    "registry.terraform.io/wrexer/wrexer" = "/absolute/path/to/terraform-provider-wrexer"
  }
  direct {}
}
```

> **Note:** With `dev_overrides` enabled, skip `terraform init` and run `terraform plan` / `terraform apply` directly inside `examples/minimal` (or any directory using `wrexer/wrexer`).

## Authentication Resolution Order
1. `endpoint` / `api_key` attributes in `provider "wrexer" {}`
2. `WREXER_API_URL` / `WREXER_API_KEY` environment variables
3. `~/.wrexer/config.json` (created by `wrexer login`)
4. Default endpoint: `https://wrexer.com/api`

## Data Sources
| Data Source | Description |
|---|---|
| `wrexer_plans` | Lists available compute, DB, VM, and K8s plans (optional `runtime` filter). |
| `wrexer_balance` | Reads current wallet balance (`balance_paise`, `reserved_balance_paise`, `balance_inr`). |

## Resources
| Resource | Notes |
|---|---|
| `wrexer_ssh_key` | Account SSH public keys (`/api/auth/ssh-keys`). Supports `terraform import`. |
| `wrexer_registry` | Container registry credentials (write-only sensitive `token`). Supports `terraform import`. |
| `wrexer_app` | Container apps with in-place image/env/replica updates, `plan_id` resize, `alias`, `connected_database_id`, and `autoscale` (HPA). Preserves redacted `••••••••` secrets and ignores backend-injected `DATABASE_URL`/`S3_*` vars. Supports `terraform import`. |
| `wrexer_database` | PostgreSQL 16, MySQL 8.4, SQLite/libSQL, and MinIO S3. Fetches real credentials via `/credentials` and supports in-place `plan_id` resize. Supports `terraform import`. |
| `wrexer_domain` | Custom domains with DNS `A` + `TXT` outputs, optional `verify = true`, and `app_id` attachment. Supports `terraform import`. |
| `wrexer_vm` | Firecracker KVM MicroVMs with in-place `http_port`/`alias` updates and SSH outputs (`ssh_host`, `ssh_port`, `ssh_command`, sensitive `private_key`). Supports `terraform import`. |
| `wrexer_vm_volume` | Persistent LVM data volumes (`1–40 GiB`). Supports `terraform import`. |
| `wrexer_vm_volume_attachment` | Attaches a volume to a VM (auto-stops/restarts VM when `manage_vm_power = true`). |
| `wrexer_cluster` | Tier-1 `vCluster` (in-place `plan_id` resize) and Tier-2 `Firecracker K3s` (`worker_count` scaling). Exports sensitive `kubeconfig` for chaining into `kubernetes`/`helm` providers. Supports `terraform import`. |

## Examples
- [examples/minimal/main.tf](examples/minimal/main.tf) — `data.wrexer_plans`, `data.wrexer_balance`, and a single free `p-tiny` app.
- [examples/complete/main.tf](examples/complete/main.tf) — Database → App + HPA + Alias, MicroVM + LVM volume + Ansible `inventory.ini` generation, and a Kubernetes cluster exporting `kubeconfig`.

## Remote State Tip (Learn Remote Backends on Wrexer)
For Terraform running from your laptop or CI (e.g., GitHub Actions), store state locally (default for learning) or use a publicly reachable remote backend like **Cloudflare R2** (free S3-compatible tier), **AWS S3**, or **HCP Terraform**. *(Wrexer's Managed **MinIO S3** has no public port on `:9000` by design, so it cannot be reached by `backend "s3"` from outside your cluster namespace.)*

## Notes
- To unlink `connected_database_id` from an app after linking it, remove the injected `DATABASE_URL` (or `S3_*`) env var in the Wrexer UI or replace the app.
- Run unit tests with `make test`.
