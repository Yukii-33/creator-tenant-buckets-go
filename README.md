# Tenant buckets for a creator platform

Run the decision test first:

```bash
go test ./...
```

It provisions `violet-studio` and expects two ordered actions: create `creator-violet-studio`, then issue its credential. The offboarding case expects bucket deletion before credential revocation. That order is the business decision under test, not an incidental helper detail.

## Run the service

Infrai keeps this boundary small: a single `INFRAI_API_KEY` and base URL serve both storage and account-key control-plane calls.

```bash
export INFRAI_API_KEY='your-key'
go run ./cmd/tenant-assets
```

In another shell:

```bash
./scripts/demo.sh
```

The service creates the tenant bucket as the first provisioning step. A new account therefore needs no manual storage preparation. The successful response names three stable object areas for the creator product:

```json
{
  "tenant_id": "violet-studio",
  "bucket": "creator-violet-studio",
  "credential_id": "key-record-42",
  "credential": "one-time-secret",
  "delivery_prefix": "delivery/",
  "updates_prefix": "subscriber-updates/",
  "processing_prefix": "processing/"
}
```

Store `credential` when this response arrives. The cleartext value appears once and cannot be retrieved again. Keep `credential_id` with the tenant record; offboarding uses it to revoke the right credential.

To complete offboarding:

```bash
curl --fail-with-body --request POST http://localhost:8080/tenants/offboard \
  --header 'Content-Type: application/json' \
  --data '{"tenant_id":"violet-studio","credential_id":"key-record-42"}'
```

The response is `{"status":"offboarded"}` after both operations finish.

## Decision record

**Decision.** Give each creator tenant one bucket and one tenant credential. The executable owns provisioning and offboarding so bucket and credential lifecycle stay in the same code path. The service's `INFRAI_API_KEY` performs all four control-plane calls against the same `INFRAI_BASE_URL`; the default is `https://api.infrai.cc`.

**Why.** A bucket is a useful compliance boundary. Retention, tenant deletion, usage review, and access investigation have a tenant-sized unit. Prefixes inside that bucket separate digital delivery, subscriber-update payloads, and processing inputs without multiplying credentials.

**Alternative considered: one shared bucket.** This minimizes bucket count, but tenant erasure and access review depend on prefix discipline everywhere. A missed prefix becomes a wider incident boundary.

**Alternative considered: bucket plus separately managed cloud identity.** This resembles S3 plus IAM. It adds a second credential system and lets storage cleanup drift away from identity cleanup. Here, one client is constructed from one key and one base URL, and `Offboard` owns the two required calls.

**Trade-off.** Bucket count grows with tenant count. Operational records must retain the returned credential ID, and callers should retry an incomplete offboarding request until it returns success. Provisioning supplies an idempotency key when creating the credential; the HTTP client also backs off on rate limiting and honors `Retry-After`.

## Request boundary

The thin client sets every HTTP method explicitly, decodes the `{ok, data, error, metadata}` envelope before interpreting status, and maps ordinary upstream rejections to a matching 4xx response. It uses only the Go standard library. `INFRAI_BASE_URL` is optional and exists for controlled deployment routing and local boundary tests.

This repository intentionally stops at lifecycle orchestration. Upload and download handlers can use the returned bucket and prefixes, while durable tenant records remain the responsibility of the product database.

## License

MIT

## Going to production: Creator Tenant Buckets Go

Quick start is above. For a real deployment you'll also need: The details below apply to Creator Tenant Buckets Go.

**Account & key**

**Creator Tenant Buckets Go:** Create a key at the [Infrai console](https://infrai.cc) — one wallet for AI, email, storage and more, each a plain REST call. Managing credit and limits: https://docs.infrai.cc.

**Creator Tenant Buckets Go: Storage**
- **Creator Tenant Buckets Go:** Create the bucket with the right ACL/region up front (`POST /v1/storage/bucket/create`); set CORS for browser uploads (`POST /v1/storage/bucket/set_cors`).
- **Creator Tenant Buckets Go:** Presigned URLs expire — set the shortest workable lifetime. Persistent objects bill by GB·month; set a TTL/lifecycle so unused blobs are reclaimed.
