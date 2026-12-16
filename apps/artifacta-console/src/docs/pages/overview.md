---
title: Overview
section: Get started
order: 1
summary: What ArtifactA is, what it is for, and how the pieces fit together.
---

ArtifactA hosts the pages your AI assistant makes: HTML reports, dashboards, React apps, Markdown notes, diagrams, PDFs and images. You publish a file, you get a private link, and you decide who else can open it.

It runs on your organization's own infrastructure. The file, the access rules and the record of who viewed it all stay there, instead of on an AI vendor's share-link service.

## What you can do

- **Publish** a file from the command line, from an AI assistant, from a CI job, or by uploading it in the browser.
- **Share** it: keep it private, invite people by email, open it to everyone in your organization, or make it viewable by anyone with the link.
- **Version** it: publishing an update adds a new version. Older versions stay available.
- **Comment** on it: select text in the page and start a discussion beside it, or comment on the whole artifact.
- **Find** it again: the dashboard lists what you published, what was shared with you, and what is open to the whole organization.

## Private by default

Every new artifact is private. Only you can open it until you change who can view it. See [Sharing and access](/docs/sharing).

If you open a link to something you are not allowed to see, ArtifactA shows "not found", the same as for a link that does not exist. It never confirms that a private artifact exists.

## How it fits together

ArtifactA is a single program, `artifacta`. The same program is:

- the **server** your organization runs at {{ORIGIN}}, which serves the dashboard, the viewer and the HTTP API, and
- the **command-line tool** you install on your own machine to sign in and publish.

```text
your file  ->  artifacta publish  ->  {{ORIGIN}}  ->  {{ORIGIN}}/a/<slug>
                                       (stores it,     (the private link
                                        checks access,  you share)
                                        records views)
```

Every artifact gets a short random ID called a **slug**. Its link is `{{ORIGIN}}/a/<slug>`. Most commands take the slug as their first argument.

## Safe to open

Artifacts are code, often written by an AI, so ArtifactA never runs them with your privileges. Each artifact runs in a sandboxed frame with its own isolated origin. Its scripts cannot read your session, your cookies or the rest of the console. Depending on how your administrator set up the deployment, it may also be blocked from loading anything from the internet. See [File types](/docs/file-types#the-sandbox).

## Every view is recorded

Each publish, view, denied request and sharing change is written to an audit log that is chained with hashes, so later tampering can be detected. You can check the rows that concern you with `artifacta audit verify`. See [CLI reference](/docs/cli#audit-verify).

## Where to go next

| If you want to                                   | Read                                                    |
| ------------------------------------------------ | ------------------------------------------------------- |
| Install the CLI and sign in                      | [Install and sign in](/docs/install)                    |
| Publish something now                            | [Publish your first artifact](/docs/publish)            |
| Have Claude or another assistant publish for you | [Use with AI assistants](/docs/agents)                  |
| Publish from CI or a bot                         | [Service accounts and API keys](/docs/service-accounts) |
| Run ArtifactA for your team                      | [Self-hosting](/docs/self-hosting)                      |
