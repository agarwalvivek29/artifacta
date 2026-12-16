import { readdirSync, readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { marked, type Token, type Tokens } from "marked";
import type { Plugin } from "vite";

// Docs at /docs (console docs spec). Pages are Markdown in src/docs/pages plus
// the repo CHANGELOG.md. At build time this plugin turns them into marked
// tokens (data, never HTML) behind the virtual module "virtual:docs"; the
// console renders the tokens as React elements, so no Markdown parser ships to
// the browser and nothing is ever inserted as raw HTML.

const ID = "virtual:docs";
const RESOLVED = "\0" + ID;

import type { DocHeading, DocPage } from "./src/docs/types";

const here = dirname(fileURLToPath(import.meta.url));

/** Heading id: lowercase, runs of non-alphanumerics become one "-". */
export function slugify(s: string): string {
  return s
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");
}

function frontmatter(src: string, file: string) {
  const m = /^---\n([\s\S]*?)\n---\n?/.exec(src);
  if (!m) throw new Error(`docs: ${file} has no frontmatter`);
  const meta: Record<string, string> = {};
  for (const line of m[1].split("\n")) {
    const i = line.indexOf(":");
    if (i > 0) meta[line.slice(0, i).trim()] = line.slice(i + 1).trim();
  }
  for (const k of ["title", "section", "order", "summary"]) {
    if (!meta[k])
      throw new Error(`docs: ${file} frontmatter is missing "${k}"`);
  }
  return { meta, body: src.slice(m[0].length) };
}

/** Plain text of a token tree (for heading ids and search). */
function plain(tokens: Token[] | undefined): string {
  if (!tokens) return "";
  return tokens
    .map((t) => {
      const any = t as Token & {
        tokens?: Token[];
        text?: string;
        items?: Token[];
      };
      if (any.tokens) return plain(any.tokens);
      if (t.type === "list") return plain(any.items);
      if (t.type === "table") {
        const tt = t as Tokens.Table;
        return [tt.header, ...tt.rows]
          .map((r) => r.map((c) => plain(c.tokens)).join(" "))
          .join(" ");
      }
      return any.text ?? "";
    })
    .join(" ");
}

/** Drops "raw" (only needed by marked) and adds ids to headings. */
function prune(
  value: unknown,
  seen: Map<string, number>,
  headings: DocHeading[],
): unknown {
  if (Array.isArray(value)) return value.map((v) => prune(v, seen, headings));
  if (!value || typeof value !== "object") return value;
  const out: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(value)) {
    if (k === "raw") continue;
    out[k] = prune(v, seen, headings);
  }
  const t = value as Token;
  if (t.type === "heading") {
    const h = t as Tokens.Heading;
    const text = plain(h.tokens).replace(/\s+/g, " ").trim();
    let id = slugify(text) || "section";
    const n = seen.get(id) ?? 0;
    seen.set(id, n + 1);
    if (n > 0) id = `${id}-${n}`;
    out.id = id;
    if (h.depth === 2 || h.depth === 3)
      headings.push({ depth: h.depth, text, id });
  }
  return out;
}

export function compilePage(slug: string, src: string, file = slug): DocPage {
  const { meta, body } = frontmatter(src, file);
  const tokens = marked.lexer(body, { gfm: true });
  const headings: DocHeading[] = [];
  const pruned = prune(tokens, new Map(), headings) as unknown[];
  return {
    slug,
    title: meta.title,
    section: meta.section,
    order: Number(meta.order) || 99,
    summary: meta.summary,
    headings,
    text: plain(tokens).replace(/\s+/g, " ").slice(0, 20000),
    tokens: pruned,
  };
}

/** CHANGELOG.md becomes the "Changelog" page (its own "# Changelog" h1 dropped). */
export function changelogPage(src: string): DocPage {
  const body = src.replace(/^# Changelog\s*\n/, "");
  return compilePage(
    "changelog",
    `---\ntitle: Changelog\nsection: Reference\norder: 9\nsummary: What changed in each release of ArtifactA.\n---\n${body}`,
    "CHANGELOG.md",
  );
}

export function docsPlugin(): Plugin {
  const pagesDir = resolve(here, "src/docs/pages");
  const changelog = resolve(here, "../../CHANGELOG.md");
  return {
    name: "artifacta-docs",
    resolveId(id) {
      return id === ID ? RESOLVED : null;
    },
    load(id) {
      if (id !== RESOLVED) return null;
      const pages: DocPage[] = [];
      for (const f of readdirSync(pagesDir)
        .filter((n) => n.endsWith(".md"))
        .sort()) {
        const file = join(pagesDir, f);
        this.addWatchFile(file);
        pages.push(compilePage(f.slice(0, -3), readFileSync(file, "utf8"), f));
      }
      this.addWatchFile(changelog);
      pages.push(changelogPage(readFileSync(changelog, "utf8")));
      return `export default ${JSON.stringify(pages)};`;
    },
  };
}
