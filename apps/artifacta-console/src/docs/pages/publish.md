---
title: Publish your first artifact
section: Get started
order: 3
summary: Publish a file from the CLI or the browser, get its link, update it, and share it.
---

This page assumes you have [installed the CLI and signed in](/docs/install).

## Publish from the CLI

```bash
artifacta publish report.html
```

The CLI uploads the file and prints one line, the artifact's link:

```text
{{ORIGIN}}/a/x7Kp2qLm9RtV4cBn
```

Open it in your browser. Only you can see it so far.

The title is the file name (`report.html`). You can change it later, see [Edit the title and description](/docs/publish#edit-the-title-and-description).

### Add a description

A description shows on the dashboard and is searchable:

```bash
artifacta publish --description "Weekly signups, cohort view" report.html
```

### Publish already shared

By default every artifact is private. To publish and share in one step, pass `--visibility`:

```bash
artifacta publish --visibility org report.html
```

| Level     | Who can open it                                                            |
| --------- | -------------------------------------------------------------------------- |
| `private` | Only you (the default)                                                     |
| `invited` | You and the people you share with                                          |
| `org`     | Everyone in your organization who is signed in; listed on their dashboards |
| `link`    | Anyone with the link, no sign-in, not listed anywhere                      |

See [Sharing and access](/docs/sharing) for the details.

## Publish from the browser

If your administrator turned on browser upload, the dashboard has an **Upload** button.

1. Click **Upload**.
2. Choose a file. Browser upload accepts HTML, PDF, PNG, JPEG, GIF, WebP and SVG, up to 25 MiB.
3. Optionally add a title and description.
4. Upload. The viewer opens on the new artifact, which is private.

If you do not see **Upload**, browser upload is turned off on this deployment. Use the CLI instead.

## Find your artifacts

```bash
artifacta ls
```

lists what you published, with each artifact's visibility, link and title. In the browser, the dashboard at {{ORIGIN}} shows the same under **Mine**.

## Publish a new version

When you change the file, publish it as a new version of the same artifact rather than a new artifact:

```bash
artifacta publish --update x7Kp2qLm9RtV4cBn report.html
```

```text
v2 → {{ORIGIN}}/a/x7Kp2qLm9RtV4cBn
```

The link stays the same and now opens version 2. Version 1 is kept and still reachable from the viewer's version picker. Nothing is ever overwritten.

A new version keeps the artifact's visibility. `--update` cannot be combined with `--visibility`; change who can view it with `artifacta visibility` instead.

For an artifact you uploaded in the browser, use **New version** in the viewer. See [Viewing and versions](/docs/viewing#versions).

List the versions:

```bash
artifacta versions x7Kp2qLm9RtV4cBn
```

## Edit the title and description

```bash
artifacta edit x7Kp2qLm9RtV4cBn --title "Signups, week 49"
artifacta edit x7Kp2qLm9RtV4cBn --description "Cohort view, EU only"
artifacta edit x7Kp2qLm9RtV4cBn --description ""    # clear it
```

Only the fields you pass change. In the viewer, the owner can do the same with the pencil next to the title.

## Share it

Invite a colleague by email:

```bash
artifacta share x7Kp2qLm9RtV4cBn priya@example.com
```

This switches the artifact to `invited` and gives that person access. They sign in and open the same link. Or use **Share** in the viewer. See [Sharing and access](/docs/sharing).

## Publish from your AI assistant

You can ask Claude Code or another assistant to make and publish the artifact for you, using your sign-in. See [Use with AI assistants](/docs/agents).

## Limits

| Limit              | Value                                                                                             |
| ------------------ | ------------------------------------------------------------------------------------------------- |
| File size          | 25 MiB per publish or version                                                                     |
| Files per artifact | One. Inline your CSS, scripts and images, or load them from the web if your deployment allows it. |
| Requests           | 120 per minute per client address on content and API routes                                       |
