# Host ArtifactA for a team

You are setting up a service that holds an organization's documents. Show the user each step that
creates, exposes or changes something, and wait for a yes before you run it.

## Ask first

1. **Where will it run?** One machine with Docker, or Kubernetes or another container platform.
2. **What address will people use?** For example `https://artifacta.example.com`. It needs HTTPS.
3. **What do people sign in with?** Okta, Google, Azure AD, Keycloak or another OpenID Connect (OIDC)
   provider. Someone who can add an application there is needed.
4. **Who should reach it?** ArtifactA is built to sit behind a VPN or other private network. Do not
   open it to the internet unless the user clearly asks for that.

| Choice                      | Metadata | Files             | Good for                          |
| --------------------------- | -------- | ----------------- | --------------------------------- |
| One machine, Docker Compose | Postgres | A folder (volume) | Most teams                        |
| Several instances           | Postgres | S3 or compatible  | Kubernetes, no downtime on deploy |

Files in a folder work with **one** instance only. Never run two with `ARTIFACTA_BLOB=file`.

## 1. Set up sign-in

In the provider, create one application with both of these redirect addresses:

- `https://<host>/callback` for the browser
- `http://127.0.0.1:53682/callback` for the CLI

Allow refresh tokens (`offline_access`), so people do not have to sign in to the CLI every day. Assign
the people who should have access. The user then has an issuer URL, a client ID and a client secret.

A server without a provider runs in single-token mode: everyone is the same person, and the CLI cannot
sign in to it. Do not use that for a team.

## 2a. One machine with Docker Compose

Copy [docker-compose.yml](../assets/docker-compose.yml) and [env.example](../assets/env.example) into a
new folder, then create `.env` with fresh secrets. This prints nothing secret:

```bash
cp env.example .env && chmod 600 .env
sed -i.bak \
  -e "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=$(openssl rand -hex 24)|" \
  -e "s|^ARTIFACTA_SESSION_SECRET=.*|ARTIFACTA_SESSION_SECRET=$(openssl rand -hex 32)|" .env
rm .env.bak
```

- Fill in the version (the latest is at
  <https://github.com/agarwalvivek29/artifacta/releases/latest>, without the `v`), the address, the
  issuer and the client ID.
- **Ask the user to put the client secret into `.env` themselves.** It should not go through the chat.
- Never commit `.env`. Do not run the `sed` again on a server in use: a new session secret signs
  everyone out, and a new database password locks the server out of its database.

```bash
docker compose up -d
docker compose exec artifacta /artifacta healthcheck localhost:8080 && echo healthy
```

It listens on `127.0.0.1:8080` only. Put a reverse proxy with HTTPS in front (next section).

## 2b. Kubernetes or another platform

There is no official chart. Write manifests in the style the user already has, using:

- Image `ghcr.io/agarwalvivek29/artifacta:<version>`, pinned to a full version. Port 8080. It runs as
  a non-root user and has no shell.
- `GET /health` for liveness and readiness.
- The same settings as `env.example`, with the secrets in the platform's secret store. Set
  `ARTIFACTA_DATABASE_URL` to a managed Postgres.
- Files in a private bucket, so more than one instance can run:
  `ARTIFACTA_BLOB=s3`, `ARTIFACTA_S3_BUCKET`, `ARTIFACTA_S3_REGION`, `ARTIFACTA_S3_ACCESS_KEY_ID`,
  `ARTIFACTA_S3_SECRET_ACCESS_KEY`, and for services other than AWS `ARTIFACTA_S3_ENDPOINT` (plus
  `ARTIFACTA_S3_FORCE_PATH_STYLE=true` for MinIO).
- The **same** `ARTIFACTA_SESSION_SECRET` on every instance.

Database tables are created and updated when the server starts.

## 3. HTTPS and the proxy

- Send `https://<host>` to port 8080, and make `ARTIFACTA_BASE_URL` exactly that address.
- Set the proxy's idle timeout **above 55 seconds**. Assistants hold a request open while they wait for
  comments, and a shorter timeout cuts them off.
- Allow uploads of at least 25 MB.
- `/metrics` needs no sign-in. Block it at the proxy if the network is shared.

## 4. Check it

```bash
curl -fsS https://<host>/health     # ok
curl -fsS https://<host>/version
curl -fsS https://<host>/.well-known/artifacta-cli   # must say "auth":"oidc"
```

Then have the user open `https://<host>` and sign in. After that, connect their CLI (the **Connect to a
server** part of the skill), publish a small page, and check that the link opens.

## Useful settings

| Setting                                                  | Does                                                                                    |
| -------------------------------------------------------- | --------------------------------------------------------------------------------------- |
| `ARTIFACTA_ORG_NAME`                                     | The organization's name in the header                                                   |
| `ARTIFACTA_UPLOAD_UI=true`                               | Lets people upload from the browser                                                     |
| `ARTIFACTA_SA_ADMIN_EMAILS`, `ARTIFACTA_SA_ADMIN_GROUPS` | Who can make service accounts for CI and bots                                           |
| `ARTIFACTA_CDN_EGRESS=allow`                             | Lets artifacts load things from the internet. Off by default; leave it off unless asked |

The server's own guide at `https://<host>/docs/self-hosting` lists every setting.

## Keeping it running

- **Back up** the database and the files together. Losing either loses artifacts. With Compose:

  ```bash
  docker compose exec -T db pg_dump -U artifacta artifacta > artifacta.sql
  docker compose cp artifacta:/data ./artifacta-files
  ```

- **Upgrade** by backing up, reading the changelog at `https://<host>/docs/changelog`, changing the
  version and restarting. Then people run `artifacta upgrade`.
- **Never** run `docker compose down -v`: `-v` deletes every artifact.
