---
page_title: "wrexer_database Resource - wrexer"
subcategory: ""
description: |-
  Manages a private Kata-isolated Wrexer database or MinIO S3 instance (PostgreSQL 16, MySQL 8.4, SQLite/libSQL, MinIO S3).
---

# wrexer_database (Resource)

Manages a private Kata-isolated database or MinIO S3-compatible object store on persistent NVMe. Zero public ports are exposed; connect from Wrexer apps over private internal DNS.

## Example Usage

```hcl
resource "wrexer_database" "main" {
  name    = "shop-db"
  engine  = "postgres"
  plan_id = "db-small"

  lifecycle {
    prevent_destroy = true
  }
}

output "db_url" {
  value     = wrexer_database.main.connection_url
  sensitive = true
}
```

## Schema

### Required

- `name` (String) Database name. **Changing this forces replacement.**

### Optional

- `engine` (String) Engine: `postgres`, `mysql`, `sqlite`, or `minio`. Defaults to `postgres`. **Changing this forces replacement.**
- `plan_id` (String) Database plan ID (e.g., `db-small`, `db-medium`, `db-large`). Defaults to `db-small`. Resized in-place.

### Read-Only

- `id` (String) Database UUID.
- `status` (String) Live database status.
- `host` (String) Private internal Kubernetes DNS hostname.
- `port` (Number) Service port (`5432`, `3306`, `8080`, or `9000`).
- `console_port` (Number) MinIO console port (`9001`) when `engine = "minio"`.
- `db_user` (String) Database username or MinIO access key.
- `db_password` (String, Sensitive) Database password or MinIO secret key.
- `db_name` (String) Default database name.
- `connection_url` (String, Sensitive) Full private connection URI (fetched via `/credentials`).

## Import

```bash
terraform import wrexer_database.main <database-uuid>
```
