# skills

ArtifactA's **assistant skills** — loadable by any skill-capable AI agent (Claude Code and
others) working with a self-hosted ArtifactA (`here.now`) instance.

- [`artifacta-setup/SKILL.md`](./artifacta-setup/SKILL.md) — getting started: connect the CLI to
  a server your organization already runs, or host a new one.
- [`artifacta-design/SKILL.md`](./artifacta-design/SKILL.md) — **load this first** before
  authoring an artifact. It pushes the design past the LLM default and keeps it valid inside
  ArtifactA's sandboxed viewer (null-origin iframe, strict CSP, no `eval`, single file,
  no phone-home). ArtifactA's equivalent of Claude's `/artifact-design`.
- [`artifacta-publish/SKILL.md`](./artifacta-publish/SKILL.md) — the publish surface: send a
  finished artifact to the instance and get a private link. A thin wrapper over the CLI/REST
  publish path ([ADR-0012](../docs/adr/0012-assistant-agnostic-publish-surfaces.md)).

## Install

```bash
npx skills add agarwalvivek29/artifacta -g
```

Installs all three skills for the assistants on your computer. Leave out `-g` to install them in
the current repository only. Update later with `npx skills update -g`. Then ask your
assistant to "set up ArtifactA".

Typical flow: **design with `artifacta-design` → `artifacta publish` via `artifacta-publish`.**
