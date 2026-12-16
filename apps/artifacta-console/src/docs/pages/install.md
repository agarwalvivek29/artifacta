---
title: Install and sign in
section: Get started
order: 2
summary: Install the artifacta CLI on macOS, Linux or Windows and sign in to this deployment.
---

You need the `artifacta` command-line tool (CLI) to publish from a terminal or let an AI assistant publish for you. You do not need it to view, share or comment; the browser does all of that.

## Install the CLI

### macOS and Linux

The install script detects your OS and CPU, downloads the release, checks its SHA-256 checksum and puts `artifacta` in `/usr/local/bin` (using `sudo` if needed, or `~/.local/bin` as a last resort).

Install the version that matches this deployment (recommended):

```bash
curl -fsSL https://raw.githubusercontent.com/agarwalvivek29/artifacta/main/install.sh | ARTIFACTA_DEPLOYMENT={{ORIGIN}} sh
```

Or install the latest release:

```bash
curl -fsSL https://raw.githubusercontent.com/agarwalvivek29/artifacta/main/install.sh | sh
```

Options, set as environment variables:

| Variable                      | Effect                                                               |
| ----------------------------- | -------------------------------------------------------------------- |
| `ARTIFACTA_DEPLOYMENT=<url>`  | Install the version that deployment runs (it reads `<url>/version`). |
| `ARTIFACTA_VERSION=0.3.0`     | Install exactly this version. Wins over the other two.               |
| `ARTIFACTA_INSTALL_DIR=<dir>` | Install somewhere other than `/usr/local/bin`.                       |

### Windows

Download the `.zip` for Windows from the [releases page](https://github.com/agarwalvivek29/artifacta/releases/latest), extract `artifacta.exe` and put it on your `PATH`.

### Containers

The CLI is also published as an image, handy in CI:

```bash
docker run --rm ghcr.io/agarwalvivek29/artifacta-cli version
```

Check the install:

```bash
artifacta version
```

## Sign in

Point the CLI at this deployment:

```bash
artifacta login {{ORIGIN}}
```

The CLI asks the server how to sign in, then opens your browser on your organization's sign-in page. After you sign in, the browser says "artifacta login complete" and the terminal prints `logged in as <your email>`. If no browser opens, copy the URL the CLI printed into one.

You only do this once per machine. The CLI keeps a refresh token and renews your session quietly. If your sign-in ever expires, commands tell you to run `artifacta login {{ORIGIN}}` again.

> **Note:** The CLI stores its settings and tokens in `~/.artifacta/config.json`, readable only by you. Set `ARTIFACTA_HOME` to keep them somewhere else.

## Check that it works

```bash
artifacta doctor
```

`doctor` checks each step and prints a line for it:

```text
server: {{ORIGIN}}
  ✓ connect
  ✓ discovery: auth=oidc
  ✓ auth: <your-id> <you@example.com>
  ✓ version: cli 0.3.0 matches deployment
all checks passed
```

`artifacta whoami` prints just the identity the server sees for you.

## Sign in to the console

Open {{ORIGIN}} in your browser and sign in with the same account. The console has no separate password; it uses your organization's sign-in.

## Keep the CLI up to date

The CLI works best when its version matches the deployment's. When they differ, normal commands print a one-line reminder at most once a day. To update:

```bash
artifacta upgrade
```

It downloads the release that matches the deployment you are signed in to, checks its signature and checksum, and replaces the binary in place. See [CLI reference](/docs/cli#upgrade) for `--check`, `--latest` and `--version`.

If the CLI was installed somewhere only root can write (such as `/usr/local/bin`), `upgrade` prints the `sudo` command to run instead.

## Next

[Publish your first artifact](/docs/publish).
