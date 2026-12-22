---
page_title: "wrexer_vm Resource - wrexer"
subcategory: ""
description: |-
  Manages a persistent Firecracker KVM MicroVM on Wrexer.
---

# wrexer_vm (Resource)

Launches and manages a persistent Ubuntu Firecracker KVM MicroVM with public SSH endpoint, optional subdomain alias, and configurable HTTP ingress port.

## Example Usage

```hcl
resource "wrexer_vm" "worker" {
  name           = "tf-worker"
  plan_id        = "vm-micro"
  os_id          = "ubuntu-24.04"
  disk_size_gb   = 5
  http_port      = 8080
  ssh_public_key = file("~/.ssh/id_ed25519.pub")
}

output "ssh_command" {
  value = wrexer_vm.worker.ssh_command
}
```

## Schema

### Required

- `name` (String) VM name (`2–24` lowercase letters, digits, or hyphens). **Changing this forces replacement.**

### Optional

- `plan_id` (String) VM plan ID (`vm-micro`, `vm-small`, `vm-medium`). Defaults to `vm-micro`. **Changing this forces replacement.**
- `os_id` (String) OS image ID (`ubuntu-24.04` or `ubuntu-22.04`). Defaults to `ubuntu-24.04`. **Changing this forces replacement.**
- `disk_size_gb` (Number) Persistent LVM root disk size in GiB (`5–40`). Defaults to `5`. **Changing this forces replacement.**
- `snapshot_id` (String) Optional snapshot ID to boot/clone from. **Changing this forces replacement.**
- `ssh_public_key` (String) Optional SSH public key injected at boot. When omitted, Wrexer generates a managed key returned in `private_key`. **Changing this forces replacement.**
- `http_port` (Number) HTTP port inside the VM exposed via Wrexer HTTPS ingress. Defaults to `80`. Updated in-place.
- `alias` (String) Optional free `*.wrexer.com` subdomain alias.

### Read-Only

- `id` (String) MicroVM UUID.
- `status` (String) Live VM status.
- `username` (String) Default SSH username (e.g., `ubuntu`).
- `ssh_host` (String) Public SSH hostname.
- `ssh_port` (Number) Public SSH NodePort (use with `ssh -p` or Ansible `ansible_port`).
- `ssh_command` (String) Ready-to-run SSH command.
- `private_key` (String, Sensitive) Managed SSH private key when available.
- `url` (String) Default HTTPS URL.
- `alias_url` (String) Alias HTTPS URL when set.
- `host_id` (String) Placement host ID.

## Import

```bash
terraform import wrexer_vm.worker <vm-uuid>
```
