---
page_title: "wrexer_ssh_key Resource - wrexer"
subcategory: ""
description: |-
  Manages an account SSH public key on Wrexer.
---

# wrexer_ssh_key (Resource)

Stores a reusable OpenSSH public key in your Wrexer account (`Settings → SSH Keys`).

## Example Usage

```hcl
resource "wrexer_ssh_key" "laptop" {
  name       = "laptop-ed25519"
  public_key = file("~/.ssh/id_ed25519.pub")
}
```

## Schema

### Required

- `name` (String) Display name for the key. **Changing this forces replacement.**
- `public_key` (String) OpenSSH public key string. **Changing this forces replacement.**

### Read-Only

- `id` (String) SSH key ID.
- `fingerprint` (String) Server-computed SSH key fingerprint.
- `created_at` (String) Creation timestamp.

## Import

```bash
terraform import wrexer_ssh_key.laptop <ssh-key-id>
```
