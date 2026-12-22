---
page_title: "wrexer_cluster Resource - wrexer"
subcategory: ""
description: |-
  Manages a Wrexer Kubernetes cluster (Tier-1 vCluster or Tier-2 Firecracker K3s) and exports kubeconfig.
---

# wrexer_cluster (Resource)

Provisions a managed Kubernetes cluster on Wrexer — either Tier-1 **vCluster** (`runc`/`kata`, in-place `plan_id` resize) or Tier-2 **Firecracker K3s** (scalable `worker_count`). Exports sensitive `kubeconfig` so you can chain directly into the official `kubernetes` and `helm` providers.

## Example Usage

```hcl
resource "wrexer_cluster" "k8s" {
  name    = "tf-cluster"
  plan_id = "vc-starter"
}

output "kubeconfig" {
  value     = wrexer_cluster.k8s.kubeconfig
  sensitive = true
}
```

### Multi-Node Firecracker K3s

```hcl
resource "wrexer_cluster" "fc" {
  name         = "tf-k3s"
  plan_id      = "fc-k8s-starter"
  worker_count = 1
}
```

## Schema

### Required

- `name` (String) Cluster name (`2–24` lowercase letters, digits, or hyphens). **Changing this forces replacement.**

### Optional

- `plan_id` (String) Cluster plan ID (e.g., `vc-starter`, `vc-pro`, `vc-kata-starter`, `fc-k8s-starter`). Defaults to `vc-starter`. vCluster plans resize in-place.
- `worker_count` (Number) Desired worker node count for Tier-2 Firecracker K3s clusters (managed via `POST/DELETE /api/clusters/:id/nodes`).
- `wait_for_ready` (Boolean) Poll until `kubeconfig` is ready during create (up to 3 minutes). Defaults to `true`.

### Read-Only

- `id` (String) Cluster UUID.
- `runtime` (String) Runtime (`runc`, `kata`, or `firecracker-k8s`).
- `status` (String) Live cluster status.
- `api_endpoint` (String) Kubernetes API endpoint URL.
- `ssh_host` (String) Control-plane SSH host (Firecracker K3s only).
- `ssh_port` (Number) Control-plane SSH port (Firecracker K3s only).
- `kubeconfig` (String, Sensitive) Raw YAML kubeconfig.

## Import

```bash
terraform import wrexer_cluster.k8s <cluster-uuid>
```
