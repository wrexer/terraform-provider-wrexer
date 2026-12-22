---
page_title: "wrexer_balance Data Source - wrexer"
subcategory: ""
description: |-
  Reads the authenticated user's Wrexer prepaid wallet balance.
---

# wrexer_balance (Data Source)

Reads your Wrexer prepaid wallet balance (`GET /api/billing/balance`).

## Example Usage

```hcl
data "wrexer_balance" "me" {}

output "balance_inr" {
  value = data.wrexer_balance.me.balance_inr
}
```

## Schema

### Read-Only

- `balance_paise` (Number) Available wallet balance in integer paise.
- `reserved_balance_paise` (Number) Reserved 1-hour hold balance in integer paise.
- `balance_inr` (Number) Available wallet balance in INR.
