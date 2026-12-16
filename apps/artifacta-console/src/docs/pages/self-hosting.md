---
title: Self-hosting
section: Run your own
order: 1
summary: Run the ArtifactA server, connect your identity provider and storage, and configure it with environment variables.
---

ArtifactA is one program, `artifacta`. `artifacta serve` runs the server: the console, the viewer and the HTTP API. It is configured entirely with `ARTIFACTA_*` environment variables.

## What you need

- A host or cluster that can run a container (or the binary directly).
- An OpenID Connect (OIDC) identity provider for sign-in, such as Okta, Keycloak, Google or Azure AD. Without one, the server runs in a single-user token mode meant only for trying it out.
- Somewhere to keep data. To start, a local folder is enough. For production and more than one server instance, use Postgres and an S3-compatible bucket.
- A TLS-terminating reverse proxy or load balancer in front. The server speaks plain HTTP on port 8080. Set its idle timeout above 55 seconds, so assistants can wait for comments.

ArtifactA is designed to sit behind your organization's network perimeter, such as a VPN. Sign-in, per-artifact access checks and the audit log still apply on top.

## Try it on your laptop

With the CLI installed, everything can run locally with no identity provider:

```bash
artifacta login                    # creates a local identity and token
artifacta serve &                  # server on http://localhost:8080
artifacta publish ./page.html      # prints "published locally → http://localhost:8080/a/<slug>"
```

`artifacta login` prints a `http://localhost:8080/login?token=...` URL. Open it once to sign the browser in. Data goes to `~/.artifacta/data`.

## Run the container

Images are published for `linux/amd64` and `linux/arm64`:

| Image                                            | Contains                                                  |
| ------------------------------------------------ | --------------------------------------------------------- |
| `ghcr.io/agarwalvivek29/artifacta:<version>`     | Server and CLI. Runs `serve` by default. Data in `/data`. |
| `ghcr.io/agarwalvivek29/artifacta-cli:<version>` | The same binary, for CI and scripts.                      |

Tags are the full version (`0.3.0`), the minor version (`0.3`) and `latest`. Pin a full version in production.

A minimal single-instance deployment with OIDC and local storage:

```bash
docker run -d --name artifacta -p 8080:8080 \
  -v artifacta-data:/data \
  -e ARTIFACTA_BASE_URL=https://artifacta.example.com \
  -e ARTIFACTA_OIDC_ISSUER=https://idp.example.com \
  -e ARTIFACTA_OIDC_CLIENT_ID=artifacta \
  -e ARTIFACTA_OIDC_CLIENT_SECRET=... \
  -e ARTIFACTA_OIDC_REDIRECT_URL=https://artifacta.example.com/callback \
  -e ARTIFACTA_OIDC_CLI_REDIRECT_URI=http://127.0.0.1:53682/callback \
  -e ARTIFACTA_SESSION_SECRET="$(openssl rand -hex 32)" \
  ghcr.io/agarwalvivek29/artifacta:0.3.0
```

> **Warning:** Keep `ARTIFACTA_SESSION_SECRET` stable across restarts and identical on every instance. Generate it once and store it in your secret manager. Changing it signs everyone out.

The image is distroless (no shell, no curl) and runs as a non-root user. For a container health check, run `/artifacta healthcheck localhost:8080`, which exits 0 when the server answers. Without the address it checks `ARTIFACTA_BASE_URL`, which goes out through your proxy.

## Sign-in with OIDC

Create one application in your identity provider:

1. **Browser sign-in.** Register `https://<your-host>/callback` as a redirect URI and set the same value in `ARTIFACTA_OIDC_REDIRECT_URL`. The server uses the client ID and secret.
2. **CLI sign-in.** The CLI uses the same client ID with PKCE and no client secret, redirecting to a loopback address on the user's machine. Register a fixed loopback URI such as `http://127.0.0.1:53682/callback` and set it in `ARTIFACTA_OIDC_CLI_REDIRECT_URI`. Providers that accept any loopback port can leave it unset.
3. **Scopes.** The CLI asks for `openid email profile offline_access`, and `groups` when the provider advertises it. Allow refresh tokens (`offline_access`) so CLI sessions renew without a browser.

Users then run `artifacta login https://<your-host>`; the CLI reads everything else from the server.

Without `ARTIFACTA_OIDC_ISSUER` and `ARTIFACTA_OIDC_CLIENT_ID`, the server falls back to single-token mode and requires `ARTIFACTA_TOKEN`. Everyone who knows the token signs in as the one identity in `ARTIFACTA_SUB` and `ARTIFACTA_EMAIL`, through a token form at `/login`. Use it only for evaluation.

## Storage

Metadata (artifacts, versions, sharing, comments, audit log) and file contents are stored separately, and each has two options.

| What     | Default                                                  | Scalable option                                          |
| -------- | -------------------------------------------------------- | -------------------------------------------------------- |
| Metadata | `ARTIFACTA_STORE=file`: JSON files under the data folder | `ARTIFACTA_STORE=postgres` with `ARTIFACTA_DATABASE_URL` |
| Files    | `ARTIFACTA_BLOB=file`: files under the data folder       | `ARTIFACTA_BLOB=s3` with the `ARTIFACTA_S3_*` settings   |

The file options need nothing else but allow only one server instance. Postgres and S3 let you run several instances behind a load balancer. The Postgres schema is created and updated automatically at startup.

The S3 option works with AWS S3 and compatible services such as MinIO, Cloudflare R2, Backblaze B2 and Wasabi. The server reads and writes the bucket with its own credentials and streams files through itself after checking access. Keep the bucket private; nothing reads it directly.

### Moving to Postgres and S3

`artifacta migrate` copies a file-store deployment into Postgres and S3, keeping the audit chain intact:

```bash
artifacta migrate \
  --from-data-dir /data \
  --to-database-url "postgres://artifacta:...@db:5432/artifacta" \
  --to-s3-bucket artifacta-bundles \
  --to-s3-endpoint https://s3.example.com --to-s3-region us-east-1 \
  --to-s3-access-key-id ... --to-s3-secret-access-key ...
```

Stop the server first. The source is only read, and a run that is interrupted can be started again; it resumes without duplicating. Each `--to-s3-*` flag falls back to the matching `ARTIFACTA_S3_*` variable. Then restart with `ARTIFACTA_STORE=postgres` and `ARTIFACTA_BLOB=s3`.

### Backups

Back up the data folder, or the Postgres database and the bucket together. Losing them loses the artifacts and the audit log.

## Configuration reference

### Core

| Variable              | Meaning                                                                                                                                                                       |
| --------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `ARTIFACTA_BASE_URL`  | The public URL of the deployment, such as `https://artifacta.example.com`. Used in links and cookies. Set it to an `https://` URL in production so cookies are marked secure. |
| `ARTIFACTA_ADDR`      | Listen address. Default `:8080`.                                                                                                                                              |
| `ARTIFACTA_DATA_DIR`  | Data folder for the file options. Default `~/.artifacta/data`; `/data` in the image.                                                                                          |
| `ARTIFACTA_LOG_LEVEL` | `debug`, `info` (default), `warn` or `error`.                                                                                                                                 |

### Sign-in settings

| Variable                                              | Meaning                                                                         |
| ----------------------------------------------------- | ------------------------------------------------------------------------------- |
| `ARTIFACTA_OIDC_ISSUER`                               | Your identity provider's issuer URL.                                            |
| `ARTIFACTA_OIDC_CLIENT_ID`                            | The application's client ID.                                                    |
| `ARTIFACTA_OIDC_CLIENT_SECRET`                        | The client secret, used for browser sign-in only.                               |
| `ARTIFACTA_OIDC_REDIRECT_URL`                         | Browser callback, `https://<your-host>/callback`.                               |
| `ARTIFACTA_OIDC_CLI_REDIRECT_URI`                     | Fixed loopback callback for the CLI, such as `http://127.0.0.1:53682/callback`. |
| `ARTIFACTA_SESSION_SECRET`                            | Signs browser session cookies. Required with OIDC.                              |
| `ARTIFACTA_TOKEN`, `ARTIFACTA_SUB`, `ARTIFACTA_EMAIL` | Single-token mode only: the token and the one identity it signs in as.          |

### Storage settings

| Variable                                                       | Meaning                                                       |
| -------------------------------------------------------------- | ------------------------------------------------------------- |
| `ARTIFACTA_STORE`                                              | `file` (default) or `postgres`.                               |
| `ARTIFACTA_DATABASE_URL`                                       | Postgres connection string.                                   |
| `ARTIFACTA_BLOB`                                               | `file` (default) or `s3`.                                     |
| `ARTIFACTA_S3_BUCKET`                                          | Bucket name.                                                  |
| `ARTIFACTA_S3_REGION`                                          | Region.                                                       |
| `ARTIFACTA_S3_ENDPOINT`                                        | Endpoint URL, for services other than AWS.                    |
| `ARTIFACTA_S3_ACCESS_KEY_ID`, `ARTIFACTA_S3_SECRET_ACCESS_KEY` | Credentials.                                                  |
| `ARTIFACTA_S3_FORCE_PATH_STYLE`                                | `true` for services that need path-style URLs, such as MinIO. |

### Features

| Variable                | Meaning                                                                                                                     |
| ----------------------- | --------------------------------------------------------------------------------------------------------------------------- |
| `ARTIFACTA_CDN_EGRESS`  | `deny` (default) or `allow`. See [Network access for artifacts](/docs/self-hosting#network-access-for-artifacts).           |
| `ARTIFACTA_UPLOAD_UI`   | `true` shows the **Upload** button and allows browser uploads and **New version**. Off by default.                          |
| `ARTIFACTA_ROOT_DOMAIN` | Turns on subdomain hosting, such as `artifacts.example.com`. See [Subdomain hosting](/docs/self-hosting#subdomain-hosting). |
| `ARTIFACTA_ORG_NAME`    | Your organization's name, shown in the header.                                                                              |
| `ARTIFACTA_LOGO_URL`    | URL of a logo image shown in the header.                                                                                    |
| `ARTIFACTA_CONSOLE`     | `console` (default) or `legacy` to serve the pre-0.3 pages, as a rollback during the 0.3 releases.                          |

### Service-account settings

| Variable                    | Meaning                                                                                                                                      |
| --------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| `ARTIFACTA_SA_ADMIN_GROUPS` | Comma-separated identity-provider groups whose members can manage service accounts. Matched against the `groups` claim of their CLI sign-in. |
| `ARTIFACTA_SA_ADMIN_EMAILS` | Comma-separated emails that can manage service accounts, as a fallback when the provider sends no groups.                                    |
| `ARTIFACTA_SA_KEY_TTLS`     | Comma-separated key lifetimes admins may choose. Default `30d,90d,never`.                                                                    |

## Network access for artifacts

`ARTIFACTA_CDN_EGRESS` decides whether artifacts may load anything from the internet when someone views them.

- **`deny` (default):** artifacts can load nothing from other hosts. At publish time, React modules are bundled with a built-in copy of React, Tailwind's CDN script is swapped for a built-in copy, and Markdown with Mermaid is fully self-contained. Viewing an artifact sends nothing outside your network.
- **`allow`:** artifacts may load fonts, scripts, styles, images and data from any `https://` host. Module imports and import maps are kept for the browser to resolve.

The setting applies when an artifact is published, so changing it does not re-process artifacts already stored. See [File types](/docs/file-types#network-access) for what users see.

## Subdomain hosting

With `ARTIFACTA_ROOT_DOMAIN=artifacts.example.com`, each artifact is also served at `https://<slug>.artifacts.example.com`, and owners can claim names like `https://q4-report.artifacts.example.com`.

You need:

- wildcard DNS, `*.artifacts.example.com`, pointing at the server, and
- a wildcard TLS certificate on your proxy.

A subdomain serves only the artifact's file (`/` and `/v/<n>`). It goes through the same access check and audit as the normal link; since browsers do not carry the console session to the subdomain, it is in practice for `link` artifacts.

## Service accounts

Service-account management is off until you set `ARTIFACTA_SA_ADMIN_GROUPS` or `ARTIFACTA_SA_ADMIN_EMAILS`. Keys keep working if you later unset both, so disable accounts first if you want bots cut off. For groups to work, your provider must send a `groups` claim in the ID token; admins who signed in before you set it up must run `artifacta login` again. See [Service accounts and API keys](/docs/service-accounts).

## Monitoring

| Endpoint       | Use                                   |
| -------------- | ------------------------------------- |
| `GET /health`  | Liveness and readiness. Returns `ok`. |
| `GET /metrics` | Prometheus metrics.                   |
| `GET /version` | The running version, used by the CLI. |

These need no sign-in. Restrict `/metrics` at your proxy if it should not be reachable by everyone. Logs are JSON lines on stdout.

On `SIGTERM` the server stops accepting connections and gives requests in progress up to 20 seconds to finish, so rolling restarts do not cut uploads off.

## Audit log

Every publish, view, denial and sharing change is appended to a hash-chained audit log in the metadata store. To verify the whole chain, run on the server host (or in the container) with the same storage settings as the server:

```bash
artifacta audit verify
```

```text
audit chain OK (18342 events)
```

## Upgrading

1. Read the [changelog](/docs/changelog) for upgrade notes.
2. Deploy the new image tag. Postgres schema changes apply automatically at startup.
3. Tell users to run `artifacta upgrade`. CLIs remind users once a day when their version differs from the server's.

Releases are signed, and `artifacta upgrade` refuses any release whose signature does not verify.
