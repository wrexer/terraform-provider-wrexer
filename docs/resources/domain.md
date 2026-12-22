---
page_title: "wrexer_domain Resource - wrexer"
subcategory: ""
description: |-
  Registers a custom domain on Wrexer, exposes DNS verification records, and optionally verifies and attaches it to an App or MicroVM.
---

# wrexer_domain (Resource)

Registers a custom domain with automatic Let's Encrypt HTTPS, outputs the DNS `A` and `TXT` records needed for ownership verification, and optionally verifies and assigns it to an App or MicroVM.

## Example Usage

```hcl
resource "wrexer_domain" "api" {
  domain = "api.example.com"
  app_id = wrexer_app.api.id
  verify = true
}

output "dns_records" {
  value = {
    a_value   = wrexer_domain.api.a_record_value
    txt_host  = wrexer_domain.api.txt_host
    txt_value = wrexer_domain.api.txt_value
  }
}
```

## Schema

### Required

- `domain` (String) Fully qualified domain name (e.g., `api.example.com`). **Changing this forces replacement.**

### Optional

- `app_id` (String) ID of an App or MicroVM to attach the verified domain to. A workload can have either a custom domain or an `alias`, not both.
- `verify` (Boolean) When `true`, calls `POST /api/domains/:id/verify`. Defaults to `false`.

### Read-Only

- `id` (String) Domain UUID.
- `verified` (Boolean) Whether DNS ownership has been verified.
- `verification_token` (String) Unique ownership token.
- `a_record_value` (String) Target IPv4 address for the DNS `A` record.
- `txt_host` (String) DNS `TXT` host (`_wrexer-verify.<domain>`).
- `txt_value` (String) DNS `TXT` value (`wrexer-verify=<token>`).

## Import

```bash
terraform import wrexer_domain.api <domain-uuid>
```
