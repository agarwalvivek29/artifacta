---
name: artifacta-setup
description: Set up ArtifactA, the self-hosted host for AI-generated artifacts. Use it to install the artifacta CLI and sign in to a server your organization already runs, to host or deploy a new ArtifactA server (laptop trial, Docker, Kubernetes), or to fix a setup that does not work - "install artifacta", "set up artifacta", "deploy artifacta", "host our own artifacta", "artifacta command not found", "not logged in", "artifacta doctor fails".
---

# Set up ArtifactA

ArtifactA is one program, `artifacta`. It is both the CLI people publish with and the server that
stores the artifacts and decides who can open them.

## Start here: which setup is it?

First look at what is already there:

```bash
command -v artifacta && artifacta version && artifacta doctor
```

If `doctor` ends in `all checks passed`, setup is done: say which server it uses and stop.

Otherwise, unless the user already told you, ask:

> **Is ArtifactA already running in your organization, or do you want to host it yourself?**
>
> 1. **It is already running.** I will install the CLI and connect it. I need the server's address.
> 2. **I want to host it** for my team.
> 3. **I just want to try it** on this computer.

Do not guess the address or pick an option for them. If they do not know whether one exists, suggest
they ask whoever runs their internal tools: hosting a second one splits the team's artifacts.

- Option 1: [Connect to a server](#connect-to-a-server)
- Option 2: read [references/hosting.md](references/hosting.md), then come back to connect the CLI
- Option 3: [Try it on this computer](#try-it-on-this-computer)

## Connect to a server

Ask for the address, for example `https://artifacta.example.com`. Many servers are only reachable on
a VPN, so check first:

```bash
curl -fsS <url>/version
```

If that fails, ask the user to check the address and their VPN before you change anything.

**1. Install the CLI** version that matches the server. This folder needs no `sudo`:

```bash
curl -fsSL https://raw.githubusercontent.com/agarwalvivek29/artifacta/main/install.sh \
  | ARTIFACTA_DEPLOYMENT=<url> ARTIFACTA_INSTALL_DIR="$HOME/.local/bin" sh
```

The script checks the download's checksum. If `artifacta` is still not found, `~/.local/bin` is not on
the `PATH`; tell the user which line to add to which shell file, and add it only if they agree.
On Windows, they download the `.zip` from
<https://github.com/agarwalvivek29/artifacta/releases/latest> and put `artifacta.exe` on the `PATH`.

**2. The user signs in.** It opens a browser on their organization's sign-in page, so ask them to run
it themselves:

```bash
artifacta login <url>
```

Never ask for, type or handle their password, code or token.

**3. Check it:**

```bash
artifacta doctor
```

It should end in `all checks passed`. Tell the user which account and server it shows.

## Try it on this computer

No sign-in provider, database or Docker needed. Install the CLI as above, leaving out
`ARTIFACTA_DEPLOYMENT`, then:

```bash
artifacta login                  # no address: makes an identity on this computer
artifacta serve                  # keep this running; http://localhost:8080
artifacta publish ./page.html    # in another terminal; prints the link
```

`artifacta login` prints a `http://localhost:8080/login?token=...` link. The user opens it once, after
`serve` is running, to sign the browser in. It works like a password, so do not repeat it elsewhere.

If port 8080 is taken, set the same two variables for every command:
`ARTIFACTA_ADDR=127.0.0.1:8123 ARTIFACTA_BASE_URL=http://localhost:8123`.

This is for one person on one computer. Nobody else can open these links. For a team, host it.

## CI jobs and bots

These do not sign in. An admin makes a service account, and the job gets two environment variables
from its secret store: `ARTIFACTA_BASE_URL` and `ARTIFACTA_API_KEY`. Making keys is the admin's task
(`artifacta sa create <name>`, then `artifacta sa key create <name>`). Never print, log or commit a
key, or ask anyone to paste one into the chat.

## When something fails

| What you see                                    | What it means                                                                                                                      |
| ----------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| `command not found`                             | Not installed, or its folder is not on the `PATH`.                                                                                 |
| `not logged in`, `session expired`              | The user runs `artifacta login <url>` again.                                                                                       |
| `doctor` fails at `connect`                     | Wrong address, VPN is off, or the server is down.                                                                                  |
| The sign-in page says access denied             | Their account is not allowed into ArtifactA at the sign-in provider. An admin there adds them.                                     |
| The sign-in page complains about a redirect URI | The server's CLI callback is not registered. See the sign-in part of [references/hosting.md](references/hosting.md).               |
| `uses local dev auth (no OIDC)` after `login`   | That server has no sign-in provider, so the CLI made an identity on this computer instead. It is **not** connected to that server. |
| `unknown command`                               | The CLI is older than the feature. Run `artifacta upgrade`; the server may need upgrading too.                                     |

## When it works

Say what is set up, which server, and which account. Then offer the next step:

- **`artifacta-design`** before making an artifact.
- **`artifacta-publish`** to publish it, and to read and answer comments on it.

Only use commands that exist; `artifacta help` lists them.
