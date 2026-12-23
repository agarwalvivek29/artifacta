---
title: Troubleshooting
section: Reference
order: 3
summary: Fixes for the most common sign-in, publishing, viewing and upgrade problems.
---

Start with `artifacta doctor`. It checks the connection, your sign-in and the version match, and tells you which step fails.

## Sign-in

### "not logged in" or "session expired"

Your stored sign-in is missing or could not be renewed. Sign in again:

```bash
artifacta login {{ORIGIN}}
```

If this happens every day, your identity provider may not be issuing refresh tokens to the CLI. The login message says "no refresh token issued" in that case. Tell your administrator.

### The browser does not open during login

Copy the URL that `artifacta login` printed into a browser on the same machine. The sign-in returns to a small server the CLI runs on `127.0.0.1`, so it must be completed on the machine where you ran the command.

### Login says it cannot bind the callback port

Another program, often a previous `artifacta login` that is still waiting, is using the port the sign-in needs. Close it and try again.

### "server advertised unknown auth mode" or "discovery failed"

Your CLI is probably too old or too new for this deployment. Install the matching version:

```bash
curl -fsSL https://raw.githubusercontent.com/agarwalvivek29/artifacta/main/install.sh | ARTIFACTA_DEPLOYMENT={{ORIGIN}} sh
```

### "forbidden: your login has no groups claim"

You ran an admin command (`artifacta sa ...`) with a sign-in from before group checks were added. Run `artifacta login {{ORIGIN}}` again.

## Publishing

### The link says "published locally" and points at localhost

The CLI is not signed in to a deployment, so it wrote to a local data folder instead. Run `artifacta login {{ORIGIN}}` and publish again.

### "payload too large"

The file is over 25 MiB. Compress images, or split the content into several artifacts.

### "--visibility applies to a new artifact"

You combined `--update` with `--visibility`. Publish the new version first, then change the visibility separately:

```bash
artifacta publish --update <slug> report.html
artifacta visibility <slug> org
```

### 404 when publishing a new version

`--update` works only on artifacts you own. Check the slug, and check you are signed in as the owner with `artifacta whoami`. An artifact published by a service account can only be updated with that account's key.

### "this artifact isn't upload-managed"

You tried **New version** in the browser on an artifact created with the CLI. Use `artifacta publish --update <slug> <file>` instead.

### There is no Upload button

Browser upload is turned off on this deployment. Publish with the CLI, or ask your administrator to enable it.

### "unsupported file type" when uploading

Browser upload accepts HTML, PDF, PNG, JPEG, GIF, WebP and SVG. Publish other types, such as Markdown or CSV, with the CLI.

## Viewing

### "This artifact isn't available" or 404

Either the link is wrong, or you do not have access. ArtifactA shows the same message in both cases on purpose. If you are signed out, it sends you to sign in first and then back to the artifact. Ask the owner to share it with you, and check that you are signed in with the email they invited.

### An artifact is blank or unstyled

The page is probably trying to load something it is not allowed to. Common causes:

- **It loads fonts, scripts or styles from the web, and this deployment is offline.** Put everything inside the file. See [File types](/docs/file-types#network-access).
- **It uses `localStorage`, `sessionStorage` or cookies.** These throw an error in the sandbox. Wrap them in `try`/`catch`, or keep state in memory.
- **It uses `eval` or a library that does.** This is blocked.
- **It is a React module that imports packages other than React.** On offline deployments only `react`, `react-dom`, `react-dom/client` and `react/jsx-runtime` are bundled. See [File types](/docs/file-types#react-and-javascript-modules).
- **The file had the wrong extension.** A file the CLI does not recognize is treated as HTML.

To see the actual error, open the browser's developer console while viewing the artifact.

### Links inside an artifact do nothing

Relative links to other files are blocked, because an artifact is a single file. Links to other websites open in a new tab, and links to anchors in the same page scroll.

### I cannot see comments I saw earlier

Comments belong to a version. If the owner published a new version, older discussions are on the older version. Pick it in the version picker. See [Comments](/docs/comments#comments-and-versions).

### My colleague's invite does not show in their dashboard

Invites by email may not appear under **Shared with me**. Send them the link; they can open it after signing in with the invited email.

## The CLI

### "run: artifacta upgrade" appears after commands

Your CLI version differs from the deployment's. Run `artifacta upgrade`. To silence the reminder, set `ARTIFACTA_NO_UPDATE_CHECK=1`.

### upgrade asks for --latest or --version

You are signed in, but the CLI could not read the deployment's version, often because you are off the VPN. Connect and retry, or choose explicitly:

```bash
artifacta upgrade --latest
artifacta upgrade --version 0.3.0
```

### upgrade says it has no write access

The CLI lives in a folder only root can write to. Run the `sudo` command it prints.

### upgrade refuses to install an older version

The deployment runs an older version than your CLI. Installing it asks for confirmation; in scripts, add `--yes`.

### A CI job publishes as the wrong person

When `ARTIFACTA_API_KEY` is set, the CLI always uses it, so set it in the job. Without it, the CLI uses whoever last ran `artifacta login` on that machine. See [Service accounts and API keys](/docs/service-accounts).

## Still stuck

Run `artifacta doctor` and `artifacta version`, and send the output (it contains no secrets) to whoever runs ArtifactA for your organization.
