# 0030 — React console as its own module, embedded in the Go binary

**Date**: 2026-11-29
**Status**: Accepted
**Deciders**: Vivek Agarwal
**Spec**: [docs/specs/46-react-console-redesign.md](../specs/46-react-console-redesign.md)
**Issue**: #46
**Related**: [0008](./0008-separate-content-origin.md) (content origin, still deferred),
[0015](./0015-anchored-comments.md) (bridge), [0023](./0023-flag-based-render-egress-and-multiformat.md) (shell CSP)

---

## Context

The whole UI is three files in `services/artifacta-api/internal/web/embed/`: `dashboard.html`
(~980 lines), `viewer.html` (~1,175 lines) and `signin.html`. They are Go `html/template` pages
(the viewer is static) with inline CSS and inline JavaScript that builds the DOM by hand. There is
no build step, no component model and no JS tests. The share dialog is copied between the dashboard
and the viewer and the copies have already drifted (the viewer guards against an unknown visibility
value, the dashboard does not).

The 0.3 → 0.6 roadmap adds a redesign with light/dark themes, Notion-style folders with sharing,
anchored comment threads with an inbox, and typed formats (Doc, Slides, Sheet, Canvas). That is far
more interactive UI than hand-managed DOM code can carry safely.

Constraints that must survive:

- One self-contained binary: `artifacta serve` and the Docker image serve everything, including in
  air-gapped deployments (no CDN at view time).
- Same origin for the UI and the API, so the `hn_session` cookie (HttpOnly, SameSite=Lax) and the
  existing auth flow keep working without CORS.
- Every existing URL keeps working: `/`, `/a/{slug}`, `/a/{slug}/raw`, `/a/{slug}/v/{n}/raw`,
  subdomain addresses, the JSON API, `/login`, `/callback`, `/logout`, `/version`.
- Schema-first types (CORE_RULES §12): domain types come from `packages/schema/proto/`.
- No infrastructure changes are needed.

---

## Decision

1. **Two modules.**
   - `services/artifacta-api` (Go) keeps the JSON API, OIDC/session auth, artifact byte serving
     (`/raw`, subdomains), the render pipeline and the CLI.
   - `apps/artifacta-console` (new) holds the whole UI: React 18 + TypeScript, built with Vite.
     The three `html/template` pages are retired once the console reaches parity.
2. **Embedded at build time.** The console's production build (`dist/`) is copied to
   `services/artifacta-api/internal/web/console/` and included with `go:embed`. Release and Docker
   builds run the console build before `go build`. There is still one binary, one image and one
   origin. During development, the Vite dev server proxies API calls to a local `artifacta serve`.
3. **Routing.** Go owns every existing route unchanged. Page routes (`/`, `/a/{slug}`, and new UI
   paths such as `/folders/...` and `/inbox`) serve the console's `index.html`. Hashed assets are
   served from `/_static/*` with `Cache-Control: immutable` and `X-Content-Type-Options: nosniff`.
   An unauthenticated page load still gets HTTP 200; the console calls `GET /me`, gets 401 and
   shows the sign-in screen, whose button goes to the server-side `/login`.
4. **Data over JSON, not templates.** The data island in `dashboard.html` is replaced by JSON
   endpoints. The console needs one new read endpoint for the dashboard library (own, shared and
   org artifacts in one response) and one for deployment settings (org name, logo, upload enabled);
   both are specified in spec 46. React's escaping replaces `html/template` escaping; rendering
   user content through `dangerouslySetInnerHTML` is forbidden by a lint rule.
5. **Types from proto.** `buf.gen.yaml` adds `protoc-gen-es`; generated TypeScript lives in
   `packages/schema/generated/ts` and the console imports only those types for domain data.
6. **Shell CSP.** Console scripts, styles and fonts load from a path-restricted source
   (`{scheme}://{host}/_static/`), never bare `'self'`: `/a/{slug}/raw` serves publisher-chosen
   content types, so `'self'` would turn any HTML-injection bug into script execution via an
   uploaded `.js` artifact. The viewer shell keeps today's policy plus that source (artifacts still
   load through `srcdoc` and inherit it, an accepted shortcut until ADR-0008, decision `a5a3c9f8`
   of the 2026-11-29 plan review) and adds `frame-ancestors 'self'`. Other console pages get a
   strict policy (spec 46, R1).
7. **What stays plain JavaScript.** The scripts injected into untrusted artifact frames (the
   selection/anchor bridge, later the anchoring engine) stay small, dependency-free scripts. They
   are built as separate Vite entries, never bundled with React, and never given access to the
   console's state, tokens or comment text.
8. **Fonts and libraries are vendored.** Newsreader, Inter and Geist Mono (OFL) are self-hosted
   woff2. All npm dependencies must be MIT/Apache/BSD/ISC/MPL licensed and are bundled, so nothing
   is fetched from a CDN at view time.

---

## Consequences

**Easier**

- Components, shared dialogs and a query cache make folders, threads and the inbox tractable.
- Unit tests for UI behaviour (Vitest + Testing Library), which the templates never had.
- One source of truth for types across Go and TypeScript.

**Harder**

- A Node toolchain (pnpm) is now part of the release and CI build. `lint.yml`, `release.yml` and
  `schema.yml` need changes (explicit approval required before editing CI).
- The binary grows by the console bundle, fonts and the PDF viewer (several MB uncompressed; the
  shell itself targets under 1 MB gzipped, typed-format renderers split into their own chunks).
- Two moving parts must stay in step: API changes need matching console changes in the same
  commit series.

**Risks**

- The CSP shortcut in decision 6 lets artifacts load the console's own `/_static` scripts, styles
  and fonts (nothing else on the origin). Mitigated by the path restriction, `nosniff` and an
  explicit MIME table on `/_static`, and tracked for removal with ADR-0008.
- The console must be built into every release binary and image; a build without it compiles
  (placeholder) but fails the release check (spec 46, R4/R5).
- Retiring the templates removes server-side rendering of the dashboard; the first paint now
  depends on JavaScript. Acceptable for an internal, authenticated tool.

---

## Alternatives considered

- **Keep vanilla JS, move it to static modules.** Smallest change, but the planned UI (folders,
  threads, inbox, four format viewers) would be hand-managed DOM code with the same drift problems
  we already have. Rejected.
- **Preact or Lit bundled with the existing Go esbuild.** Lighter, no Node in the build, but a
  smaller ecosystem for the grids, slide export and editor pieces the formats need. Rejected in
  favour of React by the decider.
- **Console as a separate container behind the ingress.** Independent deploys, but needs ingress
  and docker-compose changes and careful same-origin routing for the session cookie, and breaks
  the single self-contained `artifacta serve`. Rejected.
