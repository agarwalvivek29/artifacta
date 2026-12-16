# Architecture — ArtifactA

> The technical source of truth. Update when architecture changes; reference in every ADR.

## System Overview

ArtifactA is a self-hostable host for AI-generated artifacts. A single Go binary
(`artifacta`) provides both the CLI (`publish`/`login`/`ls`) and the viewer server
(`serve`). Artifacts are stored as opaque bundles in a blob store the operator controls;
metadata, grants, and an inbuilt hash-chained audit trail live in the operator's own
store. Every view passes the app's own authorization decision before any bytes are served.
Defining constraint (ArtifactA, see [ADR-0011](docs/adr/0011-vpn-fronted-threat-model.md)):
the instance is deployed **behind the corporate VPN** (the network perimeter); the app's own
auth + RBAC + audit are retained as **defense-in-depth and for compliance**, never the sole
boundary.

## Service Map

| Service         | Language | Type       | Responsibility                                                   | Primary DB                 | Queue |
| --------------- | -------- | ---------- | ---------------------------------------------------------------- | -------------------------- | ----- |
| `artifacta-api` | Go       | REST + CLI | Publish, authorization-gated viewer serving, RBAC, inbuilt audit | File store (v0) → Postgres | —     |

Frontend: v0 embeds a minimal sandboxed-iframe viewer in the binary; a forked
artifact-runtime lands in `apps/` for render parity (v2).

## Data Flow

```
[AI assistant / human] ── artifacta publish ──▶ artifacta-api (CLI path)
                                                 │ write bytes → BlobStore (fs)
                                                 │ write metadata → Store (file)  + audit
[Viewer / recipient] ── GET /a/{slug} ─────────▶ artifacta-api (HTTP)
                          GET /a/{slug}/raw ────▶ Auth.Identify → domain.CanView
                                                   allow → BlobStore.Get → stream + audit(view)
                                                   deny  → 404 + audit(deny)   (fails closed)
```

## Core Domain Model

| Entity              | Proto file                                          | Key fields                                                                 | Lifecycle                                                                                                                                                                                          | Events                                                 |
| ------------------- | --------------------------------------------------- | -------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------ |
| Artifact            | `packages/schema/proto/artifacta/v1/artifact.proto` | slug, owner_sub, owner_email, title, description, visibility, content_type | visibility: PRIVATE→INVITED→ORG→LINK (owner-set; LINK = no-login, VPN-gated, ADR-0018). owner_email + optional description are denormalized, searchable metadata (ADR-0025), never used by CanView | audit: PUBLISH / VIEW                                  |
| Grant               | `packages/schema/proto/artifacta/v1/artifact.proto` | slug, grantee_sub (immutable), granted_by                                  | created / revoked                                                                                                                                                                                  | audit: SHARE                                           |
| AuditEvent          | `packages/schema/proto/artifacta/v1/audit.proto`    | seq, principal_sub, action, allowed, prev_hash, hash                       | append-only hash chain                                                                                                                                                                             | —                                                      |
| Comment             | `packages/schema/proto/artifacta/v1/artifact.proto` | id, slug, version, author, body, resolved, anchor, parent_id               | a root comment is a thread (same id); `resolved` is the only authority. Do not add fields: 0.3.0 rejects unknown ones (ADR-0032)                                                                   | —                                                      |
| Thread, CommentMeta | `packages/schema/proto/artifacta/v1/threads.proto`  | keyed by comment id: who resolved or acknowledged, `via`                   | optional facts about a comment                                                                                                                                                                     | —                                                      |
| ThreadEvent         | `packages/schema/proto/artifacta/v1/threads.proto`  | slug, epoch, seq, type                                                     | newest 1,000 per artifact; lets agents wait for changes. Not an audit trail                                                                                                                        | created / replied / resolved / reopened / acknowledged |

All domain types are schema-first (Rule 12): defined in proto, generated to Go, imported
by the service — never redefined in service code.

## Technology Stack

| Layer   | Technology                                               | Reason                                                                               |
| ------- | -------------------------------------------------------- | ------------------------------------------------------------------------------------ |
| Backend | Go                                                       | Single static binary, trivial self-host, low footprint; excellent for a CLI + server |
| Schema  | Protobuf + buf (Go codegen)                              | Single source of truth for domain types                                              |
| Store   | File or PostgreSQL (`ARTIFACTA_STORE`)                   | Deployer's choice: zero-dep file store, or GORM/Postgres (auto-migrating) for scale  |
| Blob    | Filesystem (default) or S3-compatible (`ARTIFACTA_BLOB`) | Operator-controlled bundle storage; S3 is backend-only, no presigned URLs (ADR-0006) |
| Viewer  | Embedded HTML (v0) → forked artifact-runtime             | Render parity with the vendor viewer                                                 |
| Infra   | Docker Compose (default) → Helm                          | Self-host simplicity first                                                           |

## Auth Strategy

ArtifactA **diverges** from the template's JWT + shared-API-key default — see
[ADR 0002](docs/adr/0002-auth-model.md). It uses a pluggable identity `Provider`
(local now; OIDC + trusted-forward-auth later) and makes the **per-artifact** decision
(`domain.CanView`) in the app. Identity is never client-asserted; grants bind to the
immutable subject. Exempt paths: `GET /health`, `GET /metrics`, `GET /version` (deployed
version + CLI-compat contract, ADR-0021), `GET /.well-known/artifacta-cli`
(CLI login discovery — public issuer/client_id only). The CLI is a public client: `artifacta
login <url>` self-configures from the discovery endpoint and holds an OIDC refresh token
(`offline_access`) so sessions persist ([ADR-0020](docs/adr/0020-cli-public-client-and-refresh.md)).

**Service accounts** ([ADR-0028](docs/adr/0028-service-accounts-and-api-keys.md)): `api.APIKeyAuth`
wraps whichever provider is configured. A `Bearer afa_…` credential is looked up by sha256 in the
store and resolves to the subject `sa:<name>`, with no fallthrough to OIDC on failure. Every other
credential passes to the inner provider unchanged, and an inner identity carrying the reserved
`sa:` prefix is rejected. Admin management lives on the single path `/serviceaccounts` and is
gated by the CLI token's `groups` claim (`ARTIFACTA_SA_ADMIN_GROUPS`) or an email allow-list
(`ARTIFACTA_SA_ADMIN_EMAILS`).

## Architectural Constraints

- All domain types defined in `packages/schema/proto/` before service code (Rule 12).
- Bundle bytes served ONLY after an authorization allow; no client-reachable pre-signed URLs.
- Fail closed: missing artifact or store error → deny (404, don't leak existence).
- Private by default; identity from a verified token/session; grants bind to immutable subject.
- Audit is inbuilt (app's own store, hash-chained) — never routed to an external system.
- Deployed behind the VPN ([ADR-0011](docs/adr/0011-vpn-fronted-threat-model.md)); app auth +
  RBAC + audit are defense-in-depth, not the sole boundary. Per-artifact authz still fails
  closed and existence is not leaked (kept as cheap defense-in-depth).

## Key ADRs

| ADR                                                         | Decision                                                                                                                                          | Status   |
| ----------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------- | -------- |
| [0001](docs/adr/0001-monorepo-structure.md)                 | Monorepo with per-service isolation                                                                                                               | Accepted |
| [0002](docs/adr/0002-auth-model.md)                         | Pluggable OIDC/local/forward-auth + per-artifact RBAC (diverges from JWT+API-key default)                                                         | Accepted |
| [0006](docs/adr/0006-s3-blob-adapter-backend-only.md)       | Selectable file/S3 blob store, backend-only (no presigned URLs; every byte gated + audited)                                                       | Accepted |
| [0009](docs/adr/0009-postgres-store-adapter.md)             | Selectable file/Postgres store (GORM, auto-migrating; label UNIQUE constraint)                                                                    | Accepted |
| [0017](docs/adr/0017-subdomain-artifact-addressing.md)      | Subdomain artifact addressing (`{slug\|label}.{root}`), host-router rewrite                                                                       | Accepted |
| [0018](docs/adr/0018-anonymous-vpn-gated-visibility.md)     | Anonymous, VPN-gated `LINK` visibility (the one `CanView` carve-out)                                                                              | Accepted |
| [0019](docs/adr/0019-invite-by-email-grants.md)             | Invite-by-email grants (email or subject; verified email matched in `CanView`)                                                                    | Accepted |
| [0020](docs/adr/0020-cli-public-client-and-refresh.md)      | CLI public-client login (discovery + PKCE) + refresh tokens; `/me`, `/artifacts` (extends 0007)                                                   | Accepted |
| [0021](docs/adr/0021-cli-upgrade-version-check.md)          | CLI `upgrade` check + `GET /version` (deployed version + min-CLI/capabilities compat contract)                                                    | Accepted |
| [0022](docs/adr/0022-observability-and-server-lifecycle.md) | Server timeouts + graceful shutdown; `slog` request logs + Prometheus `/metrics` (route labels via `r.Pattern`)                                   | Accepted |
| [0025](docs/adr/0025-artifact-search-and-pagination.md)     | Artifact search (`GET /artifacts/search`) + page-based pagination (`common/v1`); `Store.SearchArtifacts` with SQL pushdown; persist `owner_email` | Accepted |
| [0029](docs/adr/0029-cli-self-update-and-version-nudge.md)  | `artifacta upgrade` installs (SHA-256 verified self-update) + daily stderr version-mismatch nudge (supersedes 0021 §5)                            | Accepted |
