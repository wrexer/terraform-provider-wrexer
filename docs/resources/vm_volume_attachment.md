---
page_title: "wrexer_vm_volume_attachment Resource - wrexer"
subcategory: ""
description: |-
  Attaches a persistent LVM data volume to a Firecracker MicroVM.
---

# wrexer_vm_volume_attachment (Resource)

Attaches a `wrexer_vm_volume` to a `wrexer_vm`. Wrexer automatically mounts attached volumes at `/mnt/data` (then `/mnt/data2`, `/mnt/data3`) on boot.

## Example Usage

```hcl
resource "wrexer_vm_volume_attachment" "data" {
  volume_id       = wrexer_vm_volume.data.id
  vm_id           = wrexer_vm.worker.id
  manage_vm_power = true
}
```

## Schema

### Required

- `volume_id` (String) ID of the `wrexer_vm_volume` to attach. **Changing this forces replacement.**
- `vm_id` (String) ID of the target `wrexer_vm`. **Changing this forces replacement.**

### Optional

- `manage_vm_power` (Boolean) Wrexer requires a VM to be stopped before attaching or detaching volumes. When `true` (default), Terraform stops the VM and restarts it afterward if it was running.

### Read-Only

- `id` (String) Composite identifier (`<volume_id>:<vm_id>`).
