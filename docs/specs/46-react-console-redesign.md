# Spec: React console and warm redesign with dark mode

**Issue**: #46
**Status**: Approved (2026-11-30, after adversarial review; see "Review resolutions")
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
- Viewer branch by content type (only the two types that are broken today change): `image/*`
  (png, jpeg, gif, webp, svg+xml) rendered by the console page itself with `<img src=/raw>`;
  `application/pdf` rendered by bundled pdf.js inside the sandboxed frame (see R9). **Every other
  content type keeps today's path exactly** (fetched as text into the srcdoc with the bridge).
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
- [ ] Given the viewer shell, then its CSP is the one defined in R1/R2, and the console shell itself
      makes no request to `fonts.googleapis.com` or any other external host (artifacts in egress
      mode may still fetch https, as today).
- [ ] Given a LINK artifact and no session, when `/a/{slug}` is opened, then the artifact and its
      comments render and no sign-in wall appears (ADR-0018).
- [ ] Given an HTML artifact, then the frame keeps `sandbox="allow-scripts allow-forms allow-popups
  allow-popups-to-escape-sandbox"` and `referrerpolicy="no-referrer"`; `<meta http-equiv=refresh>`
      is stripped; relative links/forms are contained; `#id` links scroll in place; absolute web
      links open in a new tab with noopener,noreferrer (ADR-0027); the injected bridge cannot be
      terminated early by a `</script` sequence.
- [ ] Given one open of `/a/{slug}` (including React StrictMode in dev), then exactly one VIEW audit
      row is written for that version; card thumbnails use `?preview=1` and write none.
- [ ] Given a deployment upgrade while a tab is open, then `index.html` is never served from cache
      (`Cache-Control: no-cache`) and a failed lazy chunk load reloads the page once.
- [ ] Given a private PNG/JPG/GIF/WebP/SVG artifact, when opened in the viewer, then it displays.
- [ ] Given a private PDF from the test corpus (text, vector, embedded TrueType/Type1, JPEG
      images, multi-page), when opened in the viewer, then all pages render inside the sandbox.
      JPX/JBIG2 images (wasm decoders) are out of scope for 0.3.0.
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
services/artifacta-api/internal/web/console/placeholder.html   tracked; served only by dev builds
services/artifacta-api/internal/web/console/dist/              build output (gitignored), //go:embed all:console
```

Build: `pnpm --filter artifacta-console build` → `dist/` → copied to
`services/artifacta-api/internal/web/console/dist/` by `scripts/build-console.sh` (also run by
`release.yml` and the Dockerfile's Node stage). See R4/R5 for how a missing build is handled.

### API Changes

#### New Endpoints

```
GET /library
Auth: session or API key (fail-closed 401)
Response (proto artifacta.v1.LibraryResponse, protojson with UseProtoNames + EmitUnpopulated):
{ "mine": [LibraryItem…], "shared": [LibraryItem…], "org": [LibraryItem…] }
LibraryItem is a projection (never the stored Artifact; no owner_sub):
{ slug, title, description, visibility: "private|invited|org|link", latest_version,
  created_at (RFC 3339), content_type, via_upload, is_owner, owner_email }
- mine: ListByOwner(caller); shared: ListByGrantee(caller);
  org: ListByVisibility(ORG) minus the caller's own (same rules as today's dashboard)

GET /console/config
Auth: none (no secrets; needed to render sign-in branding)
Response (proto artifacta.v1.ConsoleConfig, protojson with UseProtoNames + EmitUnpopulated):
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

## Review resolutions (adversarial review, 2026-11-30)

These override anything above that conflicts with them.

- **R1 · Shell CSP (High).** The viewer shell no longer widens the inherited policy blindly. Console
  scripts load from a **path-restricted source** `{scheme}://{host}/_static/` (built per request
  from the request host), never bare `'self'`. Viewer page: today's policy (deny or egress mode)
  plus that `/_static/` source in `script-src`, `style-src` and `font-src`, plus `'self'` in
  `img-src` for egress mode (shell-rendered images), plus `frame-ancestors 'self'`.
  `script-src 'unsafe-inline'` stays only because the srcdoc artifact needs it. Other console
  pages (`/`): `default-src 'none'; script-src {host}/_static/; style-src {host}/_static/
'unsafe-inline'; font-src {host}/_static/; img-src 'self' data: [logo origin]; connect-src 'self';
frame-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'self'`.
- **R2 · Same-origin script URLs (High).** `/a/{slug}/raw` serves publisher-chosen content types,
  so `'self'` would let an HTML-injection bug load `<script src=/a/evil/raw>`. The path-restricted
  source in R1 closes this without changing `/raw` (raw bytes and headers stay unchanged).
- **R3 · Anonymous LINK viewers (High).** Only `/` gates on `GET /me`. `/a/{slug}` loads from
  `GET /artifacts/{slug}` regardless of session and shows the denied panel on 404 (AC added).
- **R4 · Embedding (High).** `//go:embed all:console` (so `_`-prefixed chunks are kept). The tracked
  `placeholder.html` keeps every Go build compiling; the server serves `dist/index.html` when present.
- **R5 · No silent placeholder in releases (High).** Release binaries and images must contain the
  real console: `release.yml` and the Dockerfile run the console build before `go build`, and a
  release check fails if `dist/index.html` is missing. A server running the placeholder logs an
  error at startup and serves a page that says the console was not built.
- **R6 · Tooling (High).** `pnpm-workspace.yaml` (apps/*, packages/schema); pnpm pinned via
  `packageManager` (10.x); lint-staged runs the console's own eslint (`pnpm --dir
apps/artifacta-console exec eslint --fix`); root `test:unit` / `test:e2e` scripts; CI TS job runs
  console lint, type-check and tests.
- **R7 · `/library` shape (Medium).** Returns `LibraryItem` projections (above): lowercase
  visibility labels like every other endpoint, `is_owner`, no `owner_sub`.
- **R8 · Schema-first exception (Medium).** New console endpoints use proto messages. The existing
  hand-built JSON endpoints (`/me`, `/artifacts/{slug}`, `/artifacts/{slug}/comments`, `/artifacts`)
  are consumed through a single typed `wire.ts` until they are migrated to proto responses
  (follow-up, tracked on #46). TS types are generated by a pinned local `protoc-gen-es` from the
  `@artifacta/schema` workspace package; `schema.yml` and `generate.sh` install Node + pnpm first.
- **R9 · PDF in the sandbox (Medium).** pdf.js and its worker are inlined into the srcdoc as classic
  scripts (fake-worker mode, `isEvalSupported: false`); the PDF bytes, CMaps and standard fonts are
  passed over the bridge. No worker, blob or wasm CSP is added. Cost: the PDF viewer document is
  ~1.5 MB, built only for PDF artifacts.
- **R10 · Sandbox and bridge (Medium).** Exact sandbox/referrerpolicy, meta-refresh stripping,
  navigation containment and `</script` splitting are acceptance criteria. The bridge is a plain,
  import-free script loaded as text (`?raw`) and appended to the srcdoc.
- **R11 · Content-type mapping (Medium).** Only images and PDFs change; everything else keeps
  today's path (see Scope).
- **R12 · Console page hardening (Medium).** See R1. The theme pre-paint script is an external,
  blocking `/_static/theme-init.js`. A configured `logo_url` origin is added to `img-src`.
- **R13 · Caching and routes (Medium).** `index.html`: `Cache-Control: no-cache`. SPA routes are an
  explicit allowlist (`/`, `/a/{slug}`); no catch-all, so unknown paths still 404. `/_static`:
  hashed files immutable, unhashed (`theme-init.js`) no-cache, no directory listing, explicit MIME
  table (.js .mjs .css .woff2 .woff .svg .json .wasm .png), `nosniff`.
- **R14 · Audit and rate limits (Medium).** The viewer fetches raw content once per explicit version
  open, outside the query cache and guarded against StrictMode double effects; no focus refetch or
  retries on raw/metadata/comments; thumbnails use `?preview=1`; `/_static` and `index.html` are not
  rate-limited.
- **R15 · Supply chain (Medium).** Pinned pnpm; `pnpm install --frozen-lockfile --ignore-scripts` in
  CI and Docker; new workflow steps pin actions by SHA in `release.yml`; the Dockerfile's Node
  stage runs on `$BUILDPLATFORM`. Binary growth (fonts, pdf.js: several MB uncompressed) is
  accepted.
- **R16 · Uploads (Low).** Upload and new-version stay native multipart form posts (303 redirect),
  unchanged from today.
- **R17 · Parity checklist (Low).** Kept: search; Cards/List; list sort with persisted sort key and
  direction; per-column list filters (type, title, visibility, kind) and the kind badge; per-page
  with persistence; pagination; live thumbnails (`?preview=1`); copy link; share (owner); upload new
  version (owner + upload UI + via_upload); "owned by" byline for others' artifacts; empty-state
  copy; reserved label names and 409/400 claim messages; "subdomain hosting not enabled" copy;
  comments with text anchors, replies, owner-only resolve, highlight click-to-focus and
  jump-to-text; version picker only when more than one version; edit title/description; toast;
  account menu; branding logo; `<noscript>`. **Intentional change:** the three collapsible sections
  become the sidebar filters (All / Mine / Shared with me / Org) from the approved design.
- **R18 · Rollout.** `ARTIFACTA_CONSOLE=legacy` serves the old templates with their exact old CSPs
  for 0.3.x; any other value (or unset) serves the console; an unrecognised value logs a warning.
  Templates and flag are removed in 0.4.0. ARCHITECTURE.md is updated in the same series.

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
