---
title: CLI reference
section: Reference
order: 1
summary: Every artifacta command, its arguments and flags, and the environment variables the CLI reads.
---

Run `artifacta help` for a short summary at any time. Commands that need a deployment fail with `run: artifacta login <url>` if you are not signed in.

Most commands take a **slug**, the random ID at the end of an artifact's link (`{{ORIGIN}}/a/<slug>`).

## Quick reference

| Command                                    | Does                                                    |
| ------------------------------------------ | ------------------------------------------------------- |
| `artifacta login <url>`                    | Sign in to a deployment                                 |
| `artifacta doctor`                         | Check connection, sign-in and version                   |
| `artifacta whoami`                         | Print who you are signed in as                          |
| `artifacta publish <file>`                 | Publish a new artifact and print its link               |
| `artifacta publish --update <slug> <file>` | Add a new version                                       |
| `artifacta versions <slug>`                | List versions                                           |
| `artifacta ls`                             | List your artifacts                                     |
| `artifacta edit <slug>`                    | Change title or description                             |
| `artifacta visibility <slug> <level>`      | Set who can view                                        |
| `artifacta share <slug> <email>`           | Invite someone                                          |
| `artifacta unshare <slug> <email>`         | Remove someone's access                                 |
| `artifacta label <slug> <name>`            | Claim a custom subdomain name                           |
| `artifacta comment add/ls/resolve`         | Work with comments                                      |
| `artifacta threads ls/wait/reply/...`      | Read feedback, wait for it and answer it                |
| `artifacta audit verify`                   | Check the audit log                                     |
| `artifacta upgrade`                        | Install the CLI version that matches the deployment     |
| `artifacta version`                        | Print the CLI version                                   |
| `artifacta sa ...`                         | Manage service accounts (admins)                        |
| `artifacta serve`                          | Run the server (operators)                              |
| `artifacta healthcheck`                    | Probe a server's health (operators)                     |
| `artifacta migrate`                        | Move a deployment's data to Postgres and S3 (operators) |

## Signing in

### login

```bash
artifacta login <url>
```

Signs in to the deployment at `<url>`, for example `artifacta login {{ORIGIN}}`. The CLI asks the server how to authenticate, opens your browser on your organization's sign-in page, and stores the result in `~/.artifacta/config.json`. Run it again any time your session expires, or to switch deployments.

`artifacta login` with no URL repeats the sign-in for the deployment you used last.

### doctor

```bash
artifacta doctor
```

Checks, in order, that the server is reachable, how it authenticates, that your sign-in is accepted, and whether your CLI version matches the deployment. Prints a line per check and stops at the first failure.

### whoami

```bash
artifacta whoami
```

Prints your identity and the deployment, for example `<id> <you@example.com>  @ {{ORIGIN}}`. With a service-account key it prints `sa:<name> (service account, via ARTIFACTA_API_KEY)`.

## Publishing

### publish

```bash
artifacta publish [--visibility <level>] [--description <text>] <file>
artifacta publish --update <slug> [--from <version>] <file>
```

Publishes `<file>` as a new artifact and prints its link. The title is the file name; change it with `artifacta edit`. The file type comes from the extension (see [File types](/docs/file-types)).

| Flag                             | Meaning                                                                                            |
| -------------------------------- | -------------------------------------------------------------------------------------------------- |
| `--visibility <level>`, `--vis`  | Create it as `private` (default), `invited`, `org` or `link`. `public` means `link`.               |
| `--description <text>`, `--desc` | A description, shown on the dashboard and searchable.                                              |
| `--update <slug>`                | Add `<file>` as a new version of an existing artifact you own. Prints `v<n> → <link>`.             |
| `--from <version>`               | With `--update`: the version you started from. Nothing is published if it is no longer the latest. |

`--update` cannot be combined with `--visibility`; a new version keeps the artifact's visibility. Flags may come before or after the file.

### versions

```bash
artifacta versions <slug>
```

Lists the artifact's versions, one per line: `v<n>  <created-at>  <note>`.

### ls

```bash
artifacta ls
```

Lists the artifacts you own on the deployment: visibility, link and title. It does not list artifacts shared with you; use the dashboard for those.

### edit

```bash
artifacta edit <slug> [--title <title>] [--description <text>]
```

Changes the title, the description, or both. Only the flags you pass are changed. `--description ""` clears the description. The title cannot be empty. Owner only.

## Sharing

### visibility

```bash
artifacta visibility <slug> <private|invited|org|link>
```

Sets who can view the artifact. `public` is accepted as another name for `link`. Owner only. See [Sharing and access](/docs/sharing#who-can-see-what).

### share

```bash
artifacta share <slug> <email-or-id>
```

Sets the visibility to `invited` and gives the person access. Pass an email address to invite by email, or a user ID. Owner only.

### unshare

```bash
artifacta unshare <slug> <email-or-id>
```

Removes that person's access. The visibility is not changed. Owner only.

### label

```bash
artifacta label <slug> <name>
```

Claims a custom subdomain name so the artifact is served at `https://<name>.<root-domain>`. Fails if the name is taken, reserved, or not a valid lowercase DNS name. If the deployment has no subdomain hosting, the name is still recorded and the normal link is printed. See [Custom subdomains](/docs/sharing#custom-subdomains).

## Comments

### comment add

```bash
artifacta comment add <slug> <text> [--reply <comment-id>]
```

Adds a comment on the whole artifact, on its latest version. With `--reply`, adds a reply to that discussion instead. Prints the new comment's ID. Quote the text so the shell passes it as one argument.

### comment ls

```bash
artifacta comment ls <slug>
```

Lists every comment on every version. Each line shows the ID, version, author, tags (`[resolved]`, `[anchored]` for comments tied to specific text) and the text. Replies are indented under their discussion. `comment list` works too.

### comment resolve

```bash
artifacta comment resolve <slug> <comment-id>
```

Marks a discussion resolved. Owner only. Pass the ID of the first comment in the discussion.

### threads ls

```bash
artifacta threads ls <slug> [--all] [--json]
```

Lists open discussions with their replies and the text they are about. `--all` adds resolved ones. The last line is a `cursor`: your position, to pass to `threads wait`. `--json` also gives `latest_version`.

### threads wait

```bash
artifacta threads wait <slug> [--since <cursor>] [--timeout <seconds>] [--json]
```

Waits until someone comments, replies, resolves or reopens, then prints the discussions that changed and a new cursor. Without `--since` it waits for changes from now on. The default timeout is 540 seconds.

Exit codes: `0` something changed, `2` nothing changed in time, `1` an error.

### threads reply, ack, resolve, reopen

```bash
artifacta threads reply <slug> <thread> <text> [--resolve]
artifacta threads ack <slug> <thread>
artifacta threads resolve <slug> <thread>
artifacta threads reopen <slug> <thread>
```

`ack` says you have seen it and are working on it; owner only. `resolve` and `reopen` work for the owner and for whoever started the discussion.

Assistants act as you, so they should say who they are: pass `--via <name>` or set `ARTIFACTA_AGENT`, for example `claude-code`. `threads wait` then ignores that assistant's own replies.

## Audit

### audit verify

```bash
artifacta audit verify
```

Fetches the audit rows that concern you (your own actions and events on artifacts you own) and checks each row's hash. It proves those rows were not altered. It cannot prove that no rows are missing between them; that check needs the full log, so an operator runs `artifacta audit verify` on the server host, where it verifies the whole chain.

## Keeping up to date

### upgrade

```bash
artifacta upgrade [--check] [--latest | --version <x.y.z>] [--yes]
```

Downloads and installs a CLI release, verifying its signature and SHA-256 checksum, then replaces the running binary.

Which version it installs, in order of precedence:

1. `--version <x.y.z>`: exactly that version.
2. `--latest`: the newest release.
3. If you are signed in: the version the deployment runs.
4. Otherwise: the newest release.

| Flag                | Meaning                                                            |
| ------------------- | ------------------------------------------------------------------ |
| `--check`           | Show the current and target versions; install nothing.             |
| `--latest`          | Install the newest release instead of the deployment's version.    |
| `--version <x.y.z>` | Install exactly this version.                                      |
| `--yes`, `-y`       | Do not ask before installing a version older than the current one. |

If you are signed in but the deployment's version cannot be read (for example, you are off the VPN), `upgrade` stops and asks you to choose `--latest` or `--version`. If it cannot write to the binary's folder, it prints the `sudo` command to run.

### version

```bash
artifacta version
```

Prints the CLI's version. `--version` and `-v` work too.

## Service accounts (admins)

```bash
artifacta sa create <name> [--description <text>]
artifacta sa list [--json]
artifacta sa disable <name>
artifacta sa key create <name> --ttl 30d|90d|never [--description <text>] [--json]
artifacta sa key list <name> [--json]
artifacta sa key revoke <name> <key-id>
```

Admin only. `sa help` prints the usage. See [Service accounts and API keys](/docs/service-accounts).

## Operator commands

These run on the server host, or in the server container. See [Self-hosting](/docs/self-hosting).

### serve

```bash
artifacta serve
```

Runs the server: dashboard, viewer and HTTP API. Configured with `ARTIFACTA_*` environment variables. Stops gracefully on Ctrl+C or SIGTERM, finishing requests in progress.

### healthcheck

```bash
artifacta healthcheck [url]
```

Requests `/health` and exits 0 if the server answers 200, non-zero otherwise. Without a URL it checks the deployment you are signed in to, or else the local listen address. The container image uses this as its health check.

### migrate

```bash
artifacta migrate --from-data-dir <path> --to-database-url <dsn> --to-s3-bucket <bucket> \
  [--to-s3-endpoint <url>] [--to-s3-region <region>] \
  [--to-s3-access-key-id <id>] [--to-s3-secret-access-key <secret>] [--to-s3-force-path-style]
```

Copies a file-store deployment onto Postgres and S3. See [Self-hosting](/docs/self-hosting#moving-to-postgres-and-s3).

## Environment variables

| Variable                      | Effect                                                                                 |
| ----------------------------- | -------------------------------------------------------------------------------------- |
| `ARTIFACTA_HOME`              | Where the CLI keeps its config and sign-in (default `~/.artifacta`).                   |
| `ARTIFACTA_BASE_URL`          | The deployment to talk to. Needed with `ARTIFACTA_API_KEY`.                            |
| `ARTIFACTA_API_KEY`           | A service-account key (`afa_...`). When set, it is used instead of any stored sign-in. |
| `ARTIFACTA_NO_UPDATE_CHECK=1` | Turn off the once-a-day "run: artifacta upgrade" reminder.                             |
| `CI`                          | When set, the upgrade reminder is also off.                                            |

The reminder is also off whenever `ARTIFACTA_API_KEY` is set. It never delays or fails a command, and is printed to stderr so it does not mix with output you capture, such as the link from `publish`.

## Output and exit codes

Commands print their result to stdout. `publish` prints only the link, so scripts can capture it:

```bash
url=$(artifacta publish report.html)
```

Errors go to stderr and the command exits non-zero.
