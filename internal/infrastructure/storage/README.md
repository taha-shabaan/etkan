# Object storage infrastructure

This directory contains the **platform-level** object storage adapters for Namy. Storage is not a domain module here: bounded contexts (for example `files`, `catalog`, `imports`) depend on the **`storage.Client`** contract and receive a concrete implementation via dependency injection.

For the full interface and DTOs, see [`internal/shared/contracts/storage`](../../shared/contracts/storage).

---

## Responsibilities

| Concern                                            | Owner                                                          |
| -------------------------------------------------- | -------------------------------------------------------------- |
| Contract (`Client`, upload/presign types)          | `internal/shared/contracts/storage`                            |
| Provider selection and wiring                      | `factory.go` (`NewClient`)                                     |
| AWS S3 and S3-compatible APIs (MinIO, R2 endpoint) | `s3/`                                                          |
| Tests and local runs without I/O                   | `noop/`                                                        |
| Future Cloudflare R2–specific adapter              | `cloudflare/` (blueprint)                                      |
| Canonical object key layout and validation         | `keygen/`                                                      |
| Environment variables                              | `internal/platform/app/config` (`StorageConfig`, `S3Settings`) |

Cross-module file **metadata** and polymorphic attachment rows remain the responsibility of a future `files` module; this layer only moves bytes and returns keys/URLs.

---

## Architecture decisions

### 1. Contract in `shared/contracts`, implementations in `infrastructure`

We follow the same pattern as email: modules and `cmd/api` depend on **`contracts/storage.Client`**, not on `s3` or `noop` packages. That keeps the application and domain layers free of AWS SDK imports and preserves a single swap point (`NewClient`).

### 2. One client, four logical buckets (`Purpose`)

We use **one** `storage.Client` instance. Callers pass a **`Purpose`** so the adapter routes to the correct bucket:

| Purpose       | String value | Typical content                                            | Access pattern                                                    |
| ------------- | ------------ | ---------------------------------------------------------- | ----------------------------------------------------------------- |
| **Media**     | `media`      | Product images and videos, tenant logos, user avatars      | Often `PublicURL` + CDN; may use presigned upload for large files |
| **Documents** | `documents`  | Invoice PDFs, expense receipts, purchase order attachments | Presigned GET/PUT; private                                        |
| **Imports**   | `imports`    | CSV and bulk import staging files                          | Short-lived; internal processing                                  |
| **Exports**   | `exports`    | Generated reports, spreadsheet exports                     | Short-lived; presigned download                                   |

Rationale:

- **Media vs documents** separates public or CDN-friendly assets from private, compliance-sensitive files (different lifecycle and IAM posture).
- **Imports / exports** stay isolated for aggressive lifecycle rules (expire after N days) without touching catalog media or legal documents.
- One DI field and one factory call; bucket names remain explicit in configuration.

### 3. Bucket-per-purpose, tenant prefix inside each bucket

We do **not** use one bucket per tenant (AWS bucket limits and provisioning complexity). We use **four named buckets** and enforce **tenant isolation in the object key prefix**:

```
tenants/{tenant_id}/{entity_type}/{entity_id}/{ulid}_{sanitized_filename}
```

The **`Purpose`** selects the bucket; the **key** layout is the same across buckets so tooling and cleanup stay predictable.

### 4. Object key and filename examples

The unique segment is a **lowercase ULID**; the filename is **sanitized** (path-safe, length-limited). Full keys always start with `tenants/{tenant_uuid}/`.

**Media bucket** (`PurposeMedia`) — CDN-friendly assets:

| entity_type | entity_id    | Original filename | Example object key                                                      |
| ----------- | ------------ | ----------------- | ----------------------------------------------------------------------- |
| `products`  | product UUID | `hero-shot.webp`  | `tenants/{tid}/products/{pid}/01k8h2n3m4p5p6q7r8s9t0v1w_hero-shot.webp` |
| `products`  | product UUID | `gallery-03.jpg`  | `tenants/{tid}/products/{pid}/01k8h2n3m4p5p6q7r8s9t0v2x_gallery-03.jpg` |
| `tenants`   | tenant UUID  | `logo-light.png`  | `tenants/{tid}/tenants/{tid}/01k8h2n3m4p5p6q7r8s9t0v3y_logo-light.png`  |
| `users`     | user UUID    | `avatar.png`      | `tenants/{tid}/users/{uid}/01k8h2n3m4p5p6q7r8s9t0v4z_avatar.png`        |

**Documents bucket** (`PurposeDocuments`) — private attachments:

| entity_type       | entity_id    | Original filename             | Example object key                                                                   |
| ----------------- | ------------ | ----------------------------- | ------------------------------------------------------------------------------------ |
| `invoices`        | invoice UUID | `INV-1042.pdf`                | `tenants/{tid}/invoices/{iid}/01k8h2n3m4p5p6q7r8s9t0v5a_INV-1042.pdf`                |
| `expenses`        | expense UUID | `receipt-cafe-2025-04-22.jpg` | `tenants/{tid}/expenses/{eid}/01k8h2n3m4p5p6q7r8s9t0v6b_receipt-cafe-2025-04-22.jpg` |
| `purchase_orders` | PO UUID      | `vendor-quote.xlsx`           | `tenants/{tid}/purchase_orders/{poid}/01k8h2n3m4p5p6q7r8s9t0v7c_vendor-quote.xlsx`   |

**Imports bucket** (`PurposeImports`) — staging for jobs:

| entity_type   | entity_id | Original filename   | Example object key                                                            |
| ------------- | --------- | ------------------- | ----------------------------------------------------------------------------- |
| `import_jobs` | job UUID  | `products-bulk.csv` | `tenants/{tid}/import_jobs/{jid}/01k8h2n3m4p5p6q7r8s9t0v8d_products-bulk.csv` |
| `import_jobs` | job UUID  | `customers.tsv`     | `tenants/{tid}/import_jobs/{jid}/01k8h2n3m4p5p6q7r8s9t0v9e_customers.tsv`     |

**Exports bucket** (`PurposeExports`) — generated downloads:

| entity_type | entity_id       | Original filename        | Example object key                                                             |
| ----------- | --------------- | ------------------------ | ------------------------------------------------------------------------------ |
| `reports`   | report run UUID | `sales-q1-2025.xlsx`     | `tenants/{tid}/reports/{rid}/01k8h2n3m4p5p6q7r8s9t0v0f_sales-q1-2025.xlsx`     |
| `exports`   | export UUID     | `inventory-snapshot.zip` | `tenants/{tid}/exports/{eid}/01k8h2n3m4p5p6q7r8s9t0v1g_inventory-snapshot.zip` |

`entity_type` is normalized to lowercase alphanumeric plus `_` / `-` (max 64 characters). Filenames are base-stripped, unsafe characters replaced, and truncated when very long (see `keygen`).

### 5. Key generation in `keygen`, not in the contract package

`shared/contracts` stays limited to interfaces and transport types. **`keygen`** owns sanitization (`entity_type`, filename) and **`ObjectKey`**. The S3 adapter generates a **ULID** per object and passes it as the unique segment. Empty unique segments are normalized to `unknown` to avoid malformed keys.

### 6. Two upload paths: server-side stream and presigned PUT

- **`Upload`**: backend streams an `io.Reader` to the object store (trusted pipelines, import workers, generated exports).
- **`PresignUpload`**: backend returns a time-limited PUT URL and the resolved key; the browser or mobile client uploads directly (large files, lower API bandwidth).

**`MaxSize`** on presign input is documented as a **hint for API-layer validation**; S3 presigned PUT does not enforce a maximum size without a POST policy, so adapters do not rely on it for enforcement.

### 7. Two read paths: public URL and presigned GET

- **`PublicURL`**: when `STORAGE_CDN_BASE_URL` is set, returns a CDN-prefixed URL. In practice this is most useful for **`PurposeMedia`** keys (product imagery, logos). Without a CDN base, the S3 adapter returns an `s3://bucket/key` style hint (not directly fetchable by browsers without presigning).
- **`PresignDownload`**: time-limited GET for private objects (typical for **`PurposeDocuments`**, exports, and any sensitive media).

Presigned TTL is controlled by **`STORAGE_PRESIGN_TTL`** (default in config: 15 minutes).

### 8. Providers: `noop`, `s3`, `cloudflare`

| Provider         | Behavior                                                                                                                                                                                                     |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `noop` (default) | No network; logs coarse metadata (lengths, purpose); synthetic URLs for tests and local runs.                                                                                                                |
| `s3`             | AWS SDK v2; supports custom endpoint and path-style access for **MinIO** and other S3-compatible endpoints.                                                                                                  |
| `cloudflare`     | Stub that returns “not implemented”; documents the extension point. R2 is S3-compatible today, so production R2 often uses the **`s3`** provider with an R2 endpoint until a dedicated package is justified. |

### 9. ULID and concurrency (S3 adapter)

Object IDs use **ULID** with a **package-level monotonic entropy source** guarded by a mutex so identifiers stay sortable and safe under concurrent use.

### 10. Logging and security

Adapters use structured **`slog`** and avoid logging secrets, presigned URLs in full, or raw filenames where unnecessary. The noop adapter logs counts and lengths, not PII.

---

## Configuration reference

Environment variables are defined on **`StorageConfig`** in [`internal/platform/app/config/config.go`](../../platform/app/config/config.go). A commented template lives in **`backend/.env.example`**.

| Variable                                      | Role                                                                                                                                                                 |
| --------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `STORAGE_PROVIDER`                            | `noop` \| `s3` \| `cloudflare`                                                                                                                                       |
| `STORAGE_PRESIGN_TTL`                         | Presigned URL lifetime                                                                                                                                               |
| `STORAGE_CDN_BASE_URL`                        | Optional CDN origin for `PublicURL` (typically fronting **media** keys)                                                                                              |
| `AWS_S3_REGION`                               | Region (required for `s3`). Project defaults target **eu-central-1** (Europe / Frankfurt); use the same value locally with MinIO if you want parity with production. |
| `AWS_S3_ENDPOINT`                             | Optional; set for MinIO or custom S3-compatible endpoints                                                                                                            |
| `AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY` | Static credentials when not using ambient IAM                                                                                                                        |
| `AWS_S3_FORCE_PATH_STYLE`                     | Usually `true` for MinIO                                                                                                                                             |
| `STORAGE_S3_BUCKET_MEDIA`                     | Product imagery, logos, avatars                                                                                                                                      |
| `STORAGE_S3_BUCKET_DOCUMENTS`                 | Invoices, receipts, private attachments                                                                                                                              |
| `STORAGE_S3_BUCKET_IMPORTS`                   | Import staging files                                                                                                                                                 |
| `STORAGE_S3_BUCKET_EXPORTS`                   | Reports and export artifacts                                                                                                                                         |

**Migration from the earlier three-bucket layout:** replace `STORAGE_S3_BUCKET_UPLOADS` with **`STORAGE_S3_BUCKET_MEDIA`** and **`STORAGE_S3_BUCKET_DOCUMENTS`**, split content by sensitivity and CDN policy. `imports` and `exports` bucket env names are unchanged.

---

## Local development with MinIO

`backend/docker-compose.yml` includes a **MinIO** service (ports **9000** API, **9001** console). Create **four** buckets matching your env vars before using `STORAGE_PROVIDER=s3`.

---

## Operations summary

| Method            | Use case                                                                       |
| ----------------- | ------------------------------------------------------------------------------ |
| `Upload`          | Server-side put with optional `Content-Length` when `Size` is known (positive) |
| `PresignUpload`   | Client-side PUT; returns `URL`, `Key`, `ExpiresAt`                             |
| `PresignDownload` | Private read via time-limited GET URL                                          |
| `PublicURL`       | Stable URL when CDN base is configured                                         |
| `Delete`          | Single-object delete                                                           |
| `DeleteByPrefix`  | Bulk delete under a prefix (for example tenant or entity cleanup)              |

---

## Dependency injection

The API process builds a client with **`storage.NewClient(&cfg.Storage, logger)`** and passes it into the application **`container`**. Modules should depend on **`contracts/storage.Client`** only.

---

## Future work

- **Cloudflare R2**: either flesh out `cloudflare/` with R2-specific behavior or standardize on `s3` + R2 endpoint and credentials.
- **Multipart uploads** for very large objects if presigned single PUT becomes a limiter.
- **`files` module**: persist attachment metadata, enforce authorization, and call this client for bytes.

---

## Related documentation

- Modular monolith and `infrastructure/` role: `backend/docs/architecture/overview.md`
- Module layer rules: `.cursor/rules/go-module-architecture.mdc`
