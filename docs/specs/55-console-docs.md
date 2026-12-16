# Spec: Console docs, Cobalt & Ink colours, Drive-style sharing, back button

**Issue**: #55
**Status**: Approved
**Author**: Vivek Agarwal
**Date**: 2026-12-16
**Services Affected**: artifacta-api (routes, CLI help), artifacta-console

---

## Summary

Four follow-ups to the 0.3.0 console (#46):

- **Docs:** every ArtifactA deployment serves its own user docs at `/docs`.
- **Colours:** the console moves from warm paper to a "Cobalt & Ink" scheme.
- **Sharing:** the Share dialog works like Google Drive's.
- **Back button:** the artifact viewer gets one.

---

## Background and Motivation

User documentation lives in the GitHub README, the agent skills and the ADRs. The console's "CLI docs" link sends people to github.com, which many users can't reach or shouldn't need. The docs also describe a generic setup, not the deployment the reader is using.

---

## Scope

### In Scope

- A docs section in the React console at `/docs` and `/docs/{page}`:
  - **Left:** a sidebar grouped by section, with search.
  - **Middle:** the article.
  - **Right:** an "On this page" list.
  - Previous and Next links.
  - Light and dark themes, and a phone layout.
- Pages:
  - Overview
  - Install and sign in
  - Publish your first artifact
  - Viewing and versions
  - Sharing and access
  - Comments
  - File types
  - Use with AI assistants
  - Service accounts and API keys
  - CLI reference
  - HTTP API
  - Troubleshooting
  - Self-hosting
  - Changelog (built from `CHANGELOG.md`)
- Pages are Markdown with frontmatter, compiled at build time into tokens. They're rendered as React elements, with no runtime Markdown parser and no raw HTML.
- `{{ORIGIN}}` in the content is shown as the deployment's own URL.
- Links to the docs from:
  - the dashboard header ("Docs")
  - the account menu
  - the sign-in page
  - the viewer's empty discussions list
  - `artifacta --help`, which prints `<server>/docs` when logged in

### Out of Scope

- Roles other than "Can view" in the Share dialog. Sharing grants view and comment only.

- Editing docs from the UI, versioned docs per release, and translations.
- Per-deployment custom pages. Admins can't add pages yet.
- Serving `install.sh` from the deployment. Install still uses the release download.

---

## Cobalt & Ink colour scheme

- **Why:** the warm paper, terracotta accent and warm dark ink read too close to other products (artifact.cafe, claude.ai). The user picked "Cobalt & Ink" from four options on 2026-12-16.
- **Palette:**
  - Light: cool paper `#F5F6F8`, ink `#0F1726`, cobalt accent `#2F56D9`.
  - Dark: `#0D1017`, ink `#E6EAF2`, accent `#7C9BFF`.
  - Body and secondary text pass 4.5:1 in both themes.
- **Where it applies:**
  - Every token in `src/theme/tokens.css`.
  - Primary buttons, using a new `--on-accent` text colour.
  - The comment highlight colour in the frame bridge.
  - Avatars, shadows and the CSV table.
  - The server's local sign-in form.
- **Unchanged:** artifacts keep their own colours. The fonts stay the same.

## Share dialog (Google Drive model)

- **Layout, top to bottom:**
  1. An "Add people by email" field.
  2. A "People with access" list: owner, then everyone with "Can view" and a remove button.
  3. A "General access" menu: Restricted, Everyone at {org}, Anyone with the link.
- **No Save step.** Each action is its own confirmation, so it applies at once:
  - choosing a menu option
  - pressing Enter (or typing a comma) after an email
  - the remove button
- **Footer:** Copy link and Done.
- **Restricted maps to the existing visibilities:**
  - With people added, it's `invited`; with none, it's `private`.
  - Adding the first person to a private artifact opens it to them.
  - Removing the last person makes it private again.
- **Custom subdomain:** for Anyone with the link, the custom name moves into a collapsible "Custom address" section.

## Back button

- The viewer header starts with "← Back".
- **Where it goes:** to the previous ArtifactA page when you came from one (same-origin referrer), otherwise to the dashboard.
- It's a real link to `/`, so opening it in a new tab works.

## Acceptance Criteria

- [ ] **Share, general access:** choosing an option in the Share dialog changes the artifact's visibility at once, with no Save.
- [ ] **Share, adding people:** entering an email gives access at once. If the artifact was private, it becomes invited.
- [ ] **Share, removing people:** removing the last invited person makes the artifact private.
- [ ] **Back button:** opening an artifact from the dashboard and pressing Back returns to the dashboard.
- [ ] **Colours:** no warm-paper colours remain in the console (light or dark).

- [ ] **Signed out:** `GET /docs` returns the console with the strict page CSP, and the Overview renders.
- [ ] **Unknown page:** `/docs/nope` shows "Page not found" with links to other pages. `/docs/a/b` returns 404 from the server.
- [ ] **Deep links:** `/docs/sharing#who-can-see-what` scrolls to that heading.
- [ ] **Search:** typing "visibility" shows Sharing and its matching headings as results.
- [ ] **Origin:** a page showing `artifacta login {{ORIGIN}}` displays the deployment's URL.
- [ ] **No HTML:** HTML in a page shows as text, and `javascript:` and protocol-relative links aren't rendered as links.
- [ ] **Broken links:** every internal `/docs/...` link and `#heading` in the shipped pages resolves. This is checked by a test.
- [ ] **CLI help:** when logged in, `artifacta --help` ends with `Docs: <base-url>/docs`.

---

## Technical Design

### Architecture Overview

```
src/docs/pages/*.md + CHANGELOG.md
        │  vite.docs.ts (build time: frontmatter, marked lexer, heading ids, search text)
        ▼
virtual:docs  ──►  features/docs/Docs.tsx (lazy chunk)  ──►  DocsMarkdown.tsx (tokens → React)
Go: GET /docs, GET /docs/{page}  →  consoleHome (index.html, consolePageCSP)
```

- `marked` is a devDependency only, used at build time.
- The docs chunk is lazy-loaded, so the dashboard and viewer bundles don't grow.
- The routes are public. They're static content that already ships in the public `/_static` bundle, so they expose nothing new. They're registered only when the React console is active, not in legacy UI mode.

### Security

- No `dangerouslySetInnerHTML`; the existing lint ban stays.
- Only `http(s)`, root-relative and `#fragment` links are rendered as links. External links open with `noopener noreferrer`.
- Docs pages use the strict console page CSP, not the viewer CSP.

---

## Test Plan

- **Vitest:**
  - compiler: heading ids, frontmatter validation, changelog page
  - renderer: escaping, safe links, origin substitution
  - page: Overview at `/docs`, not found, search, Previous and Next
  - shipped docs: core pages exist, and there are no broken internal links
- **Go:**
  - `/docs` and `/docs/{page}` serve the index for everyone, with the page CSP
  - `/docs/a/b` returns 404
- **Manual:** screenshots in light and dark at 1440 and 390 on a local `artifacta serve`.
