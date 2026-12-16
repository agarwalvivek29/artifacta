import { render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { marked, type Token } from "marked";
import pages from "virtual:docs";
import { changelogPage, compilePage, slugify } from "../../../vite.docs";
import type { DocPage } from "../../docs/types";
import { DocsMarkdown, safeHref, withOrigin } from "./DocsMarkdown";
import { DocsView } from "./Docs";
import { neighbours, ordered, search } from "./pages";

const page = (slug: string, body: string, extra = "") =>
  compilePage(
    slug,
    `---\ntitle: ${slug} title\nsection: Get started\norder: 1\nsummary: About ${slug}.\n${extra}---\n${body}`,
  );

function renderDocs(path: string, list: DocPage[]) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path="/docs" element={<DocsView pages={list} />} />
          <Route path="/docs/:page" element={<DocsView pages={list} />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("docs compiler", () => {
  it("gives headings stable, unique ids and lists h2/h3 for the table of contents", () => {
    const p = page(
      "x",
      "## Who can see what?\n\ntext\n\n### Org\n\n## Who can see what?\n\n#### deep",
    );
    expect(p.headings).toEqual([
      { depth: 2, text: "Who can see what?", id: "who-can-see-what" },
      { depth: 3, text: "Org", id: "org" },
      { depth: 2, text: "Who can see what?", id: "who-can-see-what-1" },
    ]);
    expect(slugify("  `artifacta publish` --update ")).toBe(
      "artifacta-publish-update",
    );
  });

  it("requires frontmatter fields", () => {
    expect(() => compilePage("bad", "---\ntitle: x\n---\nbody")).toThrow(
      /section/,
    );
  });

  it("turns the changelog into a Reference page without its own h1", () => {
    const p = changelogPage(
      "# Changelog\n\nIntro.\n\n## 0.3.0 — 2026-12-16\n\n### Added\n\n- thing\n",
    );
    expect(p.slug).toBe("changelog");
    expect(p.section).toBe("Reference");
    expect(p.headings[0]).toEqual({
      depth: 2,
      text: "0.3.0 — 2026-12-16",
      id: "0-3-0-2026-12-16",
    });
  });
});

describe("docs renderer", () => {
  it("never renders HTML from the page: tags show as text", () => {
    const p = page(
      "x",
      "<script>alert(1)</script>\n\nHi <img src=x onerror=alert(1)> and `<b>`\n\n[bad](javascript:alert(1))",
    );
    const { container } = render(
      <MemoryRouter>
        <DocsMarkdown tokens={p.tokens} origin="https://a.example" />
      </MemoryRouter>,
    );
    expect(container.querySelector("script, img, b")).toBeNull();
    expect(container.textContent).toContain("<script>alert(1)</script>");
    expect(container.querySelector('a[href^="javascript"]')).toBeNull();
  });

  it("fills in the deployment URL and keeps only safe links", () => {
    expect(withOrigin("artifacta login {{ORIGIN}}", "https://a.example")).toBe(
      "artifacta login https://a.example",
    );
    expect(safeHref("/docs/x")).toBe("internal");
    expect(safeHref("#top")).toBe("fragment");
    expect(safeHref("https://x.y")).toBe("external");
    expect(safeHref("//evil.example")).toBeNull();
    expect(safeHref("javascript:alert(1)")).toBeNull();
    const p = page(
      "x",
      "Run `artifacta login {{ORIGIN}}`.\n\n```bash\ncurl {{ORIGIN}}/version\n```",
    );
    const { container } = render(
      <MemoryRouter>
        <DocsMarkdown tokens={p.tokens} origin="https://a.example" />
      </MemoryRouter>,
    );
    expect(container.textContent).toContain(
      "artifacta login https://a.example",
    );
    expect(container.textContent).toContain("curl https://a.example/version");
  });
});

describe("docs page", () => {
  const list = [
    page("overview", "## Start\n\nHello."),
    page("sharing", "## Visibility\n\nOrg and link.", ""),
  ];

  it("opens the overview at /docs and shows the page", () => {
    renderDocs("/docs", list);
    expect(
      screen.getByRole("heading", { level: 1, name: "overview title" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "sharing title" }),
    ).toBeInTheDocument();
  });

  it("shows a not-found page for an unknown slug", () => {
    renderDocs("/docs/nope", list);
    expect(
      screen.getByRole("heading", { level: 1, name: "Page not found" }),
    ).toBeInTheDocument();
  });

  it("searches titles, headings and text", () => {
    expect(search(list, "visibility")[0].page.slug).toBe("sharing");
    expect(
      search(list, "visibility").some((h) => h.heading?.id === "visibility"),
    ).toBe(true);
    expect(search(list, "nothing-like-this")).toEqual([]);
  });

  it("links pages in reading order", () => {
    const { prev, next } = neighbours(list, "sharing");
    expect(prev?.slug).toBe("overview");
    expect(next).toBeUndefined();
  });
});

describe("shipped docs", () => {
  it("has the core pages, each with a title, section and summary", () => {
    const slugs = pages.map((p) => p.slug);
    for (const s of [
      "overview",
      "install",
      "publish",
      "sharing",
      "comments",
      "file-types",
      "cli",
      "api",
      "changelog",
    ]) {
      expect(slugs).toContain(s);
    }
    for (const p of pages) {
      expect(p.title && p.section && p.summary).toBeTruthy();
    }
    expect(ordered(pages)[0].slug).toBe("overview");
  });

  it("only links to docs pages and headings that exist", () => {
    const ids = new Map(
      pages.map((p) => [
        p.slug,
        new Set(p.headings.map((h) => h.id).concat(allIds(p.tokens))),
      ]),
    );
    const broken: string[] = [];
    for (const p of pages) {
      for (const href of links(p.tokens as Token[])) {
        const m = /^\/docs(?:\/([^#]*))?(?:#(.*))?$/.exec(href);
        if (!m) continue;
        const slug = m[1] || "overview";
        if (!ids.has(slug)) broken.push(`${p.slug} → ${href}`);
        else if (m[2] && !ids.get(slug)!.has(m[2]))
          broken.push(`${p.slug} → ${href} (no such heading)`);
      }
    }
    expect(broken).toEqual([]);
  });
});

function links(tokens: Token[] | undefined): string[] {
  const out: string[] = [];
  marked.walkTokens(tokens ?? [], (t) => {
    if (t.type === "link") out.push((t as { href: string }).href);
  });
  return out;
}

function allIds(tokens: unknown[]): string[] {
  const out: string[] = [];
  marked.walkTokens(tokens as Token[], (t) => {
    const id = (t as { id?: string }).id;
    if (id) out.push(id);
  });
  return out;
}
