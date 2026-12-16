---
title: Viewing and versions
section: Using ArtifactA
order: 1
summary: Find artifacts on the dashboard, open them in the viewer, and move between versions.
---

## The dashboard

Open {{ORIGIN}} and sign in. The dashboard lists every artifact you can open.

### Library

The **Library** sidebar groups them:

| Group              | What it shows                                                                                              |
| ------------------ | ---------------------------------------------------------------------------------------------------------- |
| **All**            | Everything below, together                                                                                 |
| **Mine**           | Artifacts you published                                                                                    |
| **Shared with me** | Artifacts shared with your account (an invite by email may not be listed here; use the link you were sent) |
| **Across org**     | Artifacts other people set to `org` visibility                                                             |

Artifacts with `link` visibility are unlisted. They appear under **Mine** for their owner and nowhere else.

### Cards and list

Switch between **cards**, which show a live preview of each artifact, and a **list** with sortable columns. Use the search box to filter by title. In the list view you can also filter by who can access an artifact and by kind of file.

Opening a preview on the dashboard is not recorded as a view. Opening the artifact is.

### Theme

Choose **light**, **dark** or **system** from your profile menu in the top right. This themes the console. Artifacts choose their own colors; a well-made artifact follows your system's light or dark setting.

## The viewer

Click an artifact to open it at `{{ORIGIN}}/a/<slug>`. The header shows:

- the **title** (owners see a pencil to edit the title and description),
- the **version picker**, for example `v3 · latest`,
- **Copy link**,
- **Share** and **New version**, for the owner (see below),
- the **N open** button, listing the artifact's discussions (see [Comments](/docs/comments)).

The artifact itself runs in a sandboxed frame below the header. Links inside it behave as follows:

- Links to a heading or anchor in the same page scroll within the page.
- Links to other websites open in a new tab.
- Relative links to other files do nothing, because an artifact is a single file.

See [File types](/docs/file-types) for how each kind of file is displayed.

## Versions

Each artifact keeps every version ever published. Versions are numbered `v1`, `v2`, and so on. Publishing a new version never changes or deletes an older one.

- The plain link `{{ORIGIN}}/a/<slug>` always opens the latest version.
- Use the version picker in the viewer to open an older one.
- From the CLI, `artifacta versions <slug>` lists them with their dates.

### Publishing a new version

How you add a version depends on how the artifact was created:

| Created with       | Add a version with                         |
| ------------------ | ------------------------------------------ |
| The CLI or the API | `artifacta publish --update <slug> <file>` |
| Browser upload     | **New version** in the viewer (owner only) |

An artifact created from the CLI does not offer **New version** in the browser. This keeps one source of truth for each artifact.

A new version can be a different kind of file from the last one, for example a PDF replacing an HTML page.

### Comments belong to a version

Comments are attached to the version they were made on. When you open a newer version, the discussions from older versions are not shown on it. Switch back to the older version to read them. See [Comments](/docs/comments#comments-and-versions).

## Raw files

Every version can also be fetched directly, which is useful for scripts:

| URL                             | Returns                   |
| ------------------------------- | ------------------------- |
| `{{ORIGIN}}/a/<slug>/raw`       | The latest version's file |
| `{{ORIGIN}}/a/<slug>/v/<n>/raw` | Version `n`               |

The same access rules apply: anything you cannot see returns 404. Opening a raw URL directly is recorded as a view.

## Custom addresses

If your administrator enabled subdomain hosting, an artifact with `link` visibility can also be served at its own address, such as `https://<slug>.<root-domain>`, or at a name you choose, such as `https://q4-report.<root-domain>`. See [Sharing and access](/docs/sharing#custom-subdomains).
