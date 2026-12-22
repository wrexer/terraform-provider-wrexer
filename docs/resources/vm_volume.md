---
page_title: "wrexer_vm_volume Resource - wrexer"
subcategory: ""
description: |-
  Manages a persistent LVM data volume for Wrexer Firecracker MicroVMs.
---

# wrexer_vm_volume (Resource)

Creates a persistent LVM block volume (`1–40 GiB`) for Firecracker MicroVMs. Attach it to a VM using `wrexer_vm_volume_attachment` (auto-mounted at `/mnt/data`).

## Example Usage

```hcl
resource "wrexer_vm_volume" "data" {
  name    = "worker-data"
  size_gb = 10
}
```

## Schema

### Required

- `name` (String) Volume name (`2–32` chars). **Changing this forces replacement.**
- `size_gb` (Number) Volume size in GiB (`1–40`). **Changing this forces replacement.**

### Read-Only

- `id` (String) Volume UUID.
- `lv_name` (String) Underlying LVM volume name.
- `host_id` (String) Placement host ID.
- `status` (String) Volume status (`available` or `attached`).
- `attached_vm_id` (String) Attached MicroVM ID, if any.

## Import

```bash
terraform import wrexer_vm_volume.data <volume-uuid>
```
