# Spec: React console and warm redesign with dark mode

**Issue**: #46
**Status**: Review
**Author**: Vivek Agarwal
**Date**: 2026-11-29
**Services Affected**: `services/artifacta-api`, `apps/artifacta-console` (new), `packages/schema`

---

## Summary

Rebuild the whole ArtifactA UI as a React console (`apps/artifacta-console`) that is compiled into
the Go binary, and ship the warm-paper redesign with light, dark and system themes. Nothing that
works today breaks: every URL, the JSON API, the CLI and every published artifact behave the same.

---

## Background and Motivation

The UI today is three Go-template pages with ~2,000 lines of inline JS/CSS and no tests
(see [ADR-0030](../adr/0030-react-console-module-split.md)). It looks dated (cool indigo, hot-pink
floating button), the viewer's CSP blocks its own Google Fonts, PDFs and images break in the
viewer (it treats every artifact as HTML), and the share dialog is duplicated and already
inconsistent. The next releases (folders #47, threads #48, typed formats #49–#53) need a component
framework.

Design reference: canvas "ArtifactA Redesign", page **Redesign** (Dashboard, Viewer, Sign in,
Share dialog, Dashboard · dark, Viewer · dark):
https://claude.ai/artifact/3mYapjinyaEC44dQ81EbRX

---

## Scope

### In Scope

- New module `apps/artifacta-console`: React 18, TypeScript (strict), Vite, React Router,
  TanStack Query, CSS variables + CSS modules, Vitest + Testing Library, ESLint.
- Build integration: the console's `dist/` is embedded in the Go binary (`go:embed`) and served
  by `artifacta serve`; Vite dev server with API proxy for local work.
- Go routing for the SPA: page routes serve `index.html`; `/_static/*` serves hashed assets.
- TypeScript types generated from proto (`protoc-gen-es`).
- Two new read endpoints the console needs (below).
- Redesign of every current screen, matching the canvas:
  - **Dashboard**: header (mark, org, CLI docs link, Upload button, account menu with theme
    toggle and sign out); left sidebar Library (All artifacts / Mine / Shared with me / Across org,
    with counts) and the "From your terminal" CLI card; serif page title; search; Cards/List
    toggle; per-page; artifact cards (live preview, access chip, version, owner, relative time,
    hover share / copy link / upload new version); list table.
  - **Viewer**: top bar (back mark, org / title breadcrumb, edit title & description, access chip,
    version picker, New version, Share, Comments with count); artifact in a framed panel;
    comments rail (today's comment features, restyled); add-comment on selected text as today.
  - **Sign in**: two-column hero, "Continue with SSO" (links to `/login`), trust row.
  - **Dialogs**: one shared Share dialog (visibility Private/Invited/Org/Link, invite by email,
    people list, automatic and custom subdomain), Upload dialog, Upload-new-version dialog,
    Edit title & description dialog.
- Theme: `system | light | dark`, warm palettes from the canvas, persisted in `localStorage`
  (wrapped in try/catch), applied before first paint (no flash).
- Self-hosted fonts: Newsreader, Inter, Geist Mono (woff2, OFL). No Google Fonts requests.
- Viewer branch by content type: HTML as today (srcdoc + bridge); images rendered by the console
  page itself; PDFs rendered by a bundled pdf.js inside the sandboxed frame with the bytes passed
  over the bridge; CSV/JSON/TXT as an escaped text preview.
- Retire `dashboard.html`, `viewer.html`, `signin.html` and their Go template code once the
  console reaches parity.

### Out of Scope

- Folders (#47), threaded/anchored comments and the inbox (#48), typed formats (#49–#53).
- A separate content origin (ADR-0008).
- Server-side rendering of the console.
- Any infrastructure, ingress or docker-compose change.

---

## Acceptance Criteria

- [ ] Given an existing artifact link `/a/{slug}`, when opened after the upgrade, then the artifact
      renders exactly as before, including its version picker and comments.
- [ ] Given `/a/{slug}/raw`, `/a/{slug}/v/{n}/raw` or a subdomain address, then responses are
      byte-for-byte unchanged, headers included.
- [ ] Given an unauthenticated visitor at `/`, then they get HTTP 200 and the sign-in screen;
      "Continue with SSO" goes to `/login`.
- [ ] Given an authenticated user, then the dashboard lists the same artifacts in the same
      groups as today (Mine, Shared with me, Org without duplicates of Mine).
- [ ] Given the theme menu, when switched to dark, light or system, then the choice persists across
      reloads, applies before first paint, and the page still renders when storage is blocked.
- [ ] Given the viewer shell, then its CSP equals today's policy plus `'self'` in `script-src` and
      `font-src` only, and no request goes to `fonts.googleapis.com` or any other external host.
- [ ] Given a private PNG/JPG/GIF/WebP/SVG artifact, when opened in the viewer, then it displays.
- [ ] Given a private PDF artifact, when opened in the viewer, then all pages render, inside the
      sandbox.
- [ ] Given the Share dialog opened from either the dashboard or the viewer, then it is the same
      component; an unknown visibility value falls back to Private instead of throwing.
- [ ] Given the 0.2.x CLI, when it runs `publish`, `ls`, `share`, `visibility`, `label`, `edit` and
      `comment` against the new server, then behaviour is unchanged.
- [ ] Given a 375 px wide screen, then the sidebar stacks, toolbars wrap, there is no horizontal
      page scroll, and all actions stay reachable.
- [ ] Keyboard: every control is reachable by Tab, dialogs trap focus and close on Esc, icon-only
      buttons have labels; text contrast is at least 4.5:1 in both themes.
- [ ] Screenshots of every screen in light and dark at 1440 and 375 px are reviewed and approved
      before the commit that switches `/` to the console.

---

## Technical Design

### Architecture Overview

```
                 ┌────────────────────── artifacta (one Go binary) ──────────────────────┐
browser ──GET /, /a/{slug}, /folders… ─▶ SPA handler ─▶ embedded console/index.html      │
        ──GET /_static/* ──────────────▶ embedded console assets (immutable, nosniff)     │
        ──GET/POST /artifacts*, /me … ─▶ existing JSON API (unchanged + 2 new reads)      │
        ──GET /a/{slug}/raw … ─────────▶ existing raw serving (unchanged)                 │
                 └─────────────────────────────────────────────────────────────────────────┘
console (React) ── fetch, same origin, hn_session cookie ──▶ API
viewer page ── srcdoc(artifact + bridge.js) ──▶ sandboxed iframe (allow-scripts, no same-origin)
```

Repository layout:

```
apps/artifacta-console/
  package.json, vite.config.ts, tsconfig.json, index.html
  src/main.tsx, src/app/routes.tsx
  src/api/            typed fetch client + TanStack Query hooks
  src/theme/          tokens.css (light/dark), theme.ts (pre-paint script)
  src/components/     Button, Chip, Dialog, Menu, Toast, Avatar, ...
  src/features/dashboard, viewer, signin, share, upload, version, edit
  src/bridge/         bridge.ts (separate Vite entry, no React, injected into srcdoc)
  src/fonts/          woff2 files
services/artifacta-api/internal/web/console/   build output copied here, go:embed (gitignored except .keep)
```

Build: `pnpm --filter artifacta-console build` → `dist/` → copied to
`services/artifacta-api/internal/web/console/` by a `make console` target (and by `release.yml` /
the Dockerfile builder stage). `go build` without a console build serves a small
"console not built" page in dev, never a panic.

### API Changes

#### New Endpoints

```
GET /library
Auth: session or API key (fail-closed 401)
Response (proto artifacta.v1.LibraryResponse, JSON):
{ "mine": [Artifact…], "shared": [Artifact…], "org": [Artifact…] }
- mine: ListByOwner(caller); shared: ListByGrantee(caller);
  org: ListByVisibility(ORG) minus the caller's own (same rules as today's dashboard)

GET /console/config
Auth: none (no secrets; needed to render sign-in branding)
Response (proto artifacta.v1.ConsoleConfig, JSON):
{ "org_name": "Aspora", "logo_url": "", "upload_enabled": true, "root_domain": "…" }
```

#### Modified Endpoints

- `GET /` and `GET /a/{slug}`: now serve the console `index.html` (HTTP 200 for everyone; auth is
  checked by the console via `GET /me`). The viewer page keeps its CSP header, with `'self'` added
  to `script-src` and `font-src`.
- New `GET /_static/{path...}`: embedded assets, `Cache-Control: public, max-age=31536000, immutable`,
  `X-Content-Type-Options: nosniff`, correct `Content-Type`; unknown paths 404.

#### Removed Endpoints

None. The HTML returned by `/` and `/a/{slug}` changes shape (SPA), which is the intended change.

### Data Model Changes

#### New Tables / Collections

None.

#### Modified Tables

None. New proto messages only (`LibraryResponse`, `ConsoleConfig`) in
`packages/schema/proto/artifacta/v1/`, plus TypeScript generation (`protoc-gen-es`) into
`packages/schema/generated/ts`.

### Queue / Event Changes

None.

### Dependencies

- Node 22 LTS + pnpm (build time only). npm packages, all MIT/Apache/BSD/ISC/MPL: react,
  react-dom, react-router, @tanstack/react-query, @bufbuild/protobuf, pdfjs-dist (Apache-2.0),
  vite, typescript, vitest, @testing-library/react, eslint.
- Fonts: Newsreader, Inter, Geist Mono (SIL OFL 1.1), self-hosted.

---

## Security Considerations

- **Auth unchanged.** Same-origin cookie session; the console never stores tokens. All existing
  authorization (CanView, owner checks, 404-not-403) stays in the API.
- **XSS.** User-controlled strings (titles, descriptions, emails, comments) render only through
  React text nodes. An ESLint rule bans `dangerouslySetInnerHTML` outside an allow-listed,
  reviewed file (none planned).
- **CSP.** Viewer shell adds `'self'` to `script-src` and `font-src` only; dashboard and other
  console pages get a CSP too (today the dashboard has none): `default-src 'self'; img-src 'self'
data:; style-src 'self' 'unsafe-inline'; frame-src 'self'; connect-src 'self'`. The srcdoc
  inheritance trade-off is recorded in ADR-0030 (decision 6).
- **Bridge.** `bridge.ts` stays a dependency-free script; the parent accepts messages only when
  `e.source === frame.contentWindow`, validates shape and size, and never sends comment text or
  credentials into the frame (as today).
- **PDF.** pdf.js runs inside the sandboxed frame; the parent fetches the bytes (with the cookie)
  and transfers them over the bridge, so the sandbox still needs no `allow-same-origin`.
- **`/console/config`** is unauthenticated and returns only branding and feature flags.

---

## Observability

- **Logs**: SPA handler logs nothing per request beyond the existing access log; `/_static` 404s
  logged at debug.
- **Metrics**: existing HTTP metrics cover the new routes (route label `/_static/*`, `/library`).
- **Alerts**: none new.

---

## Testing Plan

**gstack test plan**: `~/.gstack/projects/agarwalvivek29-here.now/apple-main-eng-review-test-plan-20261129-204657.md`

### Affected Pages / Routes

- `/` (dashboard / sign-in), `/a/{slug}` (viewer), `/_static/*`, `/library`, `/console/config`.

### Unit Tests

- Go: SPA handler (page routes return index.html; `/_static` headers, MIME, 404); viewer CSP header
  contains `'self'` only in `script-src` and `font-src`; `/library` grouping and dedupe matches the
  old dashboard logic; `/console/config` contents; "console not built" fallback.
- Console (Vitest): theme init (system/light/dark, storage blocked); Share dialog (unknown
  visibility → Private, invite, claim label); dashboard filters/search/sort/pagination; viewer
  content-type branch; bridge message validation (foreign source, oversize, unknown type ignored).

### Integration Tests

- `tests/e2e/`: old CLI flows against a server with the console embedded (publish, ls, share,
  comment); raw and subdomain responses unchanged; `/` returns 200 with and without a session.
- Visual QA with gstack browse: every screen, light/dark, 1440/375, compared with the canvas.

---

## Migration / Rollout Plan

- **Database migrations**: no.
- **Breaking changes**: no for API, CLI, artifacts and URLs. The page HTML changes to the SPA.
- **Feature flag**: `ARTIFACTA_CONSOLE=legacy` keeps serving the old templates for one release
  (0.3.x) as a fallback; default is the console. The templates and flag are removed in 0.4.0.
- **Rollback plan**: set `ARTIFACTA_CONSOLE=legacy` and restart, or deploy 0.2.x; no data changes.

---

## Open Questions

| Question                                                                                | Owner | Status |
| --------------------------------------------------------------------------------------- | ----- | ------ |
| CI workflow edits (lint, release, schema) need explicit approval before they are made   | Vivek | Open   |
| Keep `ARTIFACTA_CONSOLE=legacy` for one release, or drop the old templates immediately? | Vivek | Open   |

---

## References

- Related ADR: [0030](../adr/0030-react-console-module-split.md)
- Related issues: #46 (this), #47 folders, #48 threads, #49 typed formats
- Design canvas: https://claude.ai/artifact/3mYapjinyaEC44dQ81EbRX (page Redesign)
