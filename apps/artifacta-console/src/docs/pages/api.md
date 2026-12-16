---
title: HTTP API
section: Reference
order: 2
summary: The REST endpoints behind the console and CLI, how to authenticate, and the request and response shapes.
---

Everything the console and CLI do goes through this HTTP API at {{ORIGIN}}. Use it when you cannot run the CLI, for example from a language without a shell or from another service.

## Authentication

Send one of these with each request:

| Credential          | How                                                                  | Who uses it                                                      |
| ------------------- | -------------------------------------------------------------------- | ---------------------------------------------------------------- |
| Browser session     | The `hn_session` cookie set when you sign in to the console          | The console                                                      |
| CLI sign-in         | `Authorization: Bearer <token>`, the ID token from `artifacta login` | The CLI                                                          |
| Service-account key | `Authorization: Bearer afa_...`                                      | CI jobs and bots, see [Service accounts](/docs/service-accounts) |

For scripts, use a service-account key. A person's CLI token is short-lived and renewed by the CLI, so it is not meant to be copied into other tools.

Endpoints marked **Public** need no credential. Everything else answers `401 Unauthorized` without one, except reading an artifact with `link` visibility.

## Errors and not found

- `401` means no valid credential was sent.
- `404` means the artifact does not exist **or** you are not allowed to see it. The two cases look identical on purpose, so the API never reveals that a private artifact exists. Owner-only actions by someone who is not the owner also answer `404`.
- `400` means the request was malformed; the body is a short plain-text reason.
- `413` means the upload is over 25 MiB.
- `429` means you hit the rate limit of 120 requests per minute per client address.

Error bodies are plain text.

## Endpoints at a glance

| Method                  | Path                                                   | Auth                | Does                                          |
| ----------------------- | ------------------------------------------------------ | ------------------- | --------------------------------------------- |
| `POST`                  | `/artifacts`                                           | Yes                 | Publish a new artifact                        |
| `POST`                  | `/artifacts/{slug}/versions`                           | Owner               | Add a version                                 |
| `POST`                  | `/artifacts/{slug}/versions/from/{n}`                  | Owner               | Add a version only if `n` is still the latest |
| `GET`                   | `/artifacts/{slug}`                                    | Can view            | Metadata and version list                     |
| `PATCH`                 | `/artifacts/{slug}`                                    | Owner               | Edit title and description                    |
| `PATCH`                 | `/artifacts/{slug}/visibility`                         | Owner               | Set visibility                                |
| `POST`                  | `/artifacts/{slug}/grants`                             | Owner               | Invite a person                               |
| `DELETE`                | `/artifacts/{slug}/grants/{grantee}`                   | Owner               | Remove a person                               |
| `PATCH`                 | `/artifacts/{slug}/label`                              | Owner               | Claim a subdomain name                        |
| `GET`                   | `/artifacts`                                           | Yes                 | List your own artifacts                       |
| `GET`                   | `/artifacts/search`                                    | Yes                 | Search everything you can see                 |
| `GET`                   | `/library`                                             | Yes                 | Everything you can see, grouped               |
| `GET`                   | `/a/{slug}/raw`                                        | Can view            | Latest version's file                         |
| `GET`                   | `/a/{slug}/v/{n}/raw`                                  | Can view            | Version `n`'s file                            |
| `POST`                  | `/artifacts/{slug}/comments`                           | Can view            | Add a comment or reply                        |
| `GET`                   | `/artifacts/{slug}/comments`                           | Can view            | List comments                                 |
| `POST`                  | `/artifacts/{slug}/comments/{id}/resolve`              | Owner               | Resolve a discussion                          |
| `GET`                   | `/artifacts/{slug}/threads`                            | Can view            | List discussions                              |
| `POST`                  | `/artifacts/{slug}/threads`                            | Can view, signed in | Start a discussion                            |
| `GET`                   | `/artifacts/{slug}/threads/wait`                       | Can view, signed in | Wait for changes                              |
| `POST`                  | `/artifacts/{slug}/threads/{id}/comments`              | Can view, signed in | Reply                                         |
| `POST`                  | `/artifacts/{slug}/threads/{id}/resolve`, `.../reopen` | Owner or starter    | Resolve or reopen                             |
| `POST`                  | `/artifacts/{slug}/threads/{id}/acknowledge`           | Owner               | Say you are working on it                     |
| `GET`                   | `/me`                                                  | Yes                 | Your identity                                 |
| `GET`                   | `/audit`                                               | Yes                 | Your audit rows                               |
| `GET`, `POST`, `DELETE` | `/serviceaccounts`                                     | Admin               | Service-account management                    |
| `GET`                   | `/health`                                              | Public              | Liveness                                      |
| `GET`                   | `/version`                                             | Public              | Server version                                |

## Publishing

### Publish a new artifact

`POST /artifacts`

Send the file itself as the request body, with its `Content-Type`. Query parameters:

| Parameter     | Meaning                                                                       |
| ------------- | ----------------------------------------------------------------------------- |
| `title`       | Title shown in the console. Default `untitled`.                               |
| `description` | Optional description, searchable.                                             |
| `visibility`  | `private` (default), `invited`, `org` or `link` (`public` also means `link`). |

```bash
curl -X POST "{{ORIGIN}}/artifacts?title=Q4%20report&visibility=org" \
  -H "Authorization: Bearer $ARTIFACTA_API_KEY" \
  -H "Content-Type: text/html; charset=utf-8" \
  --data-binary @report.html
```

Response `201 Created`:

```json
{
  "slug": "x7Kp2qLm9RtV4cBn",
  "url": "{{ORIGIN}}/a/x7Kp2qLm9RtV4cBn",
  "visibility": "org"
}
```

Use `text/markdown` for Markdown, which is rendered to HTML when you publish, and the matching type for images, PDFs, CSV and so on. A missing `Content-Type` is treated as HTML. See [File types](/docs/file-types).

### Add a version

`POST /artifacts/{slug}/versions`

Same body and `Content-Type` as publishing. Optional `?note=<text>` is stored with the version and shown by `artifacta versions`. Owner only.

To avoid replacing someone else's work, publish to `/artifacts/{slug}/versions/from/{n}`, where `n` is the version you started from. If it is no longer the latest, the answer is `409` with `{ "code": "version_conflict", "current_version": 4 }` and nothing is stored.

Response `201 Created`:

```json
{
  "slug": "x7Kp2qLm9RtV4cBn",
  "version": 2,
  "url": "{{ORIGIN}}/a/x7Kp2qLm9RtV4cBn"
}
```

## Reading

### Artifact metadata

`GET /artifacts/{slug}`

```json
{
  "slug": "x7Kp2qLm9RtV4cBn",
  "title": "Q4 report",
  "description": "",
  "visibility": "org",
  "latest_version": 2,
  "is_owner": true,
  "via_upload": false,
  "upload_enabled": true,
  "versions": [
    {
      "n": 1,
      "created_at": "2026-12-15T17:02:00Z",
      "created_by": "<id>",
      "content_type": "text/html; charset=utf-8"
    },
    {
      "n": 2,
      "created_at": "2026-12-16T09:30:00Z",
      "created_by": "<id>",
      "content_type": "text/html; charset=utf-8"
    }
  ],
  "label": "",
  "subdomain_url": "",
  "root_domain": "",
  "grantees": [{ "id": "priya@example.com", "email": "priya@example.com" }],
  "owner_email": "you@example.com"
}
```

`grantees` and `owner_email` are filled in only for the owner. `via_upload` tells you whether the artifact was created by browser upload.

### The file

`GET /a/{slug}/raw` returns the latest version's file with its content type. `GET /a/{slug}/v/{n}/raw` returns version `n`. Each request is recorded as a view, except when `?preview=1` is added (the dashboard uses this for thumbnails).

`GET /a/{slug}` (without `/raw`) is the viewer page in the console, not the file.

### Your artifacts

`GET /artifacts` lists the artifacts you own:

```json
[
  {
    "slug": "x7Kp2qLm9RtV4cBn",
    "title": "Q4 report",
    "visibility": "org",
    "latest_version": 2,
    "url": "{{ORIGIN}}/a/x7Kp2qLm9RtV4cBn",
    "created_at": "2026-12-15T17:02:00Z"
  }
]
```

### Search

`GET /artifacts/search` searches everything you can see: your own, shared with you, and `org` artifacts.

| Parameter    | Meaning                                   |
| ------------ | ----------------------------------------- |
| `q`          | Text to search for                        |
| `email`      | Filter by an email address                |
| `visibility` | `private`, `invited`, `org` or `link`     |
| `page`       | Page number, from 1                       |
| `page_size`  | Results per page, default 20, maximum 100 |
| `sort_by`    | `created_at` (default) or `title`         |
| `sort_order` | `desc` (default) or `asc`                 |

The response has `items` (each with `slug`, `title`, `visibility`, `latest_version`, `url`, `label`, `owner_email`, `created_at`, `description`) and `page` (`page`, `page_size`, `total`, `total_pages`, `has_next`, `has_prev`).

### Library

`GET /library` returns everything you can see in three lists, `mine`, `shared` and `org` (org artifacts other than your own), as the console's dashboard shows them.

## Sharing

All owner only.

### Set visibility

`PATCH /artifacts/{slug}/visibility`

```json
{ "visibility": "link" }
```

### Invite a person

`POST /artifacts/{slug}/grants`

```json
{ "email": "priya@example.com" }
```

or `{ "grantee_sub": "<user-id>" }`. Answers `201 Created`, also when the person already had access. A grant only takes effect while the visibility is `invited`, so set that too.

### Remove a person

`DELETE /artifacts/{slug}/grants/{grantee}`, where `{grantee}` is the URL-encoded email or user ID. `404` if they had no grant.

### Edit title and description

`PATCH /artifacts/{slug}`

```json
{ "title": "Q4 report, final", "description": "Approved by finance" }
```

Send only the fields you want to change. An empty `description` clears it; an empty `title` is rejected.

### Claim a subdomain name

`PATCH /artifacts/{slug}/label`

```json
{ "label": "q4-report" }
```

Response: `{ "slug": "...", "label": "q4-report", "subdomain_url": "https://q4-report.<root-domain>" }`. `409 Conflict` if the name is taken, `400` if it is invalid or reserved.

## Comments

### Add a comment

`POST /artifacts/{slug}/comments`. Anyone who can view the artifact can comment.

```json
{
  "body": "This number should be 1,204.",
  "version": 2,
  "anchor": {
    "quote": "Total signups: 1,240",
    "prefix": "Weekly summary. ",
    "suffix": " across all regions",
    "start": 0,
    "end": 0
  },
  "parent_id": ""
}
```

| Field       | Meaning                                                                                                                                                                                                               |
| ----------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `body`      | Required. Up to 4,000 characters.                                                                                                                                                                                     |
| `version`   | Version the comment is on. Default: the latest.                                                                                                                                                                       |
| `anchor`    | Optional. Ties the comment to text. `quote` is the exact text (up to 2,000 characters); `prefix` and `suffix` are up to 64 characters around it, to tell repeated text apart. `start` and `end` are optional offsets. |
| `parent_id` | Optional. The ID of a discussion's first comment, to post a reply. A reply takes its parent's version and ignores `anchor`.                                                                                           |

Response `201 Created`, the new comment:

```json
{
  "id": "k3Jd9QpL2mXa7VtR",
  "version": 2,
  "author_email": "you@example.com",
  "created_at": "2026-12-16T10:04:00Z",
  "body": "This number should be 1,204.",
  "resolved": false,
  "anchor": {
    "quote": "Total signups: 1,240",
    "prefix": "Weekly summary. ",
    "suffix": " across all regions",
    "start": 0,
    "end": 0
  }
}
```

### List comments

`GET /artifacts/{slug}/comments` returns all comments on all versions as a flat list, in the same shape. Replies have `parent_id` set. Add `?version=<n>` to get one version's comments.

### Resolve a discussion

`POST /artifacts/{slug}/comments/{id}/resolve`, where `{id}` is the discussion's first comment. Owner only. Answers `200`.

### Discussions

The `threads` endpoints show the same comments grouped by discussion. Use them for anything that reacts to feedback.

- `GET /artifacts/{slug}/threads` returns `{ "threads": [...], "cursor": "...", "latest_version": 3 }`. Add `?status=open` or `?status=resolved` to filter. A discussion's `id` is its first comment's ID.
- `POST /artifacts/{slug}/threads` takes `body`, and optionally `version`, `anchor` (as above) and `via`.
- `POST /artifacts/{slug}/threads/{id}/comments` takes `body` and optionally `via`.

`via` is the name of the tool acting for you, such as `claude-code`. It is shown next to your name and grants nothing.

`GET /artifacts/{slug}/threads/wait?since=<cursor>&timeout=<seconds>` answers when something changes, or after the timeout (at most 50 seconds) with `"timed_out": true`. Pass the returned `cursor` next time. `"resync": true` means the cursor is too old: list the discussions again. Add `exclude_via=<name>` to ignore changes you made with that tool.

These endpoints allow 300 requests per minute per person.

## Identity and audit

`GET /me` returns `{ "sub": "...", "email": "...", "kind": "user" }`, or `"kind": "service_account"` for a key.

`GET /audit` returns the audit rows that concern you, used by `artifacta audit verify`.

## Service accounts

`/serviceaccounts` is the admin API behind `artifacta sa`. It accepts only a bearer token (a CLI sign-in), not the browser session, and answers `404` when service accounts are not enabled and `403` for non-admins. Use the CLI rather than calling it directly; see [Service accounts and API keys](/docs/service-accounts).

## Public endpoints

| Path                             | Returns                                                                   |
| -------------------------------- | ------------------------------------------------------------------------- |
| `GET /health`                    | `ok` with `200` when the server is up                                     |
| `GET /version`                   | `{ "version": "0.3.0", "min_cli_version": "...", "capabilities": [...] }` |
| `GET /.well-known/artifacta-cli` | How the CLI should sign in (used by `artifacta login`)                    |
