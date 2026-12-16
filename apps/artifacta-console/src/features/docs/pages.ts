import type { DocPage } from "../../docs/types";

export const SECTIONS = [
  "Get started",
  "Using ArtifactA",
  "Agents and automation",
  "Reference",
  "Run your own",
];

/** Pages in reading order: by section, then by order within it. */
export function ordered(pages: DocPage[]): DocPage[] {
  const rank = (s: string) => {
    const i = SECTIONS.indexOf(s);
    return i < 0 ? SECTIONS.length : i;
  };
  return pages
    .slice()
    .sort(
      (a, b) =>
        rank(a.section) - rank(b.section) ||
        a.order - b.order ||
        a.title.localeCompare(b.title),
    );
}

export function grouped(
  pages: DocPage[],
): { section: string; pages: DocPage[] }[] {
  const out: { section: string; pages: DocPage[] }[] = [];
  for (const p of ordered(pages)) {
    const g = out.find((x) => x.section === p.section);
    if (g) g.pages.push(p);
    else out.push({ section: p.section, pages: [p] });
  }
  return out;
}

export type SearchHit = {
  page: DocPage;
  heading?: { text: string; id: string };
};

/** Every word of the query must appear in the page; matching headings are linked directly. */
export function search(
  pages: DocPage[],
  query: string,
  limit = 12,
): SearchHit[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  if (words.length === 0) return [];
  const hits: { hit: SearchHit; score: number }[] = [];
  for (const page of ordered(pages)) {
    const hay =
      `${page.title} ${page.summary} ${page.headings.map((h) => h.text).join(" ")} ${page.text}`.toLowerCase();
    if (!words.every((w) => hay.includes(w))) continue;
    const title = page.title.toLowerCase();
    const titleScore = words.every((w) => title.includes(w)) ? 10 : 0;
    hits.push({ hit: { page }, score: titleScore + 1 });
    for (const h of page.headings) {
      const t = h.text.toLowerCase();
      if (words.every((w) => t.includes(w)))
        hits.push({ hit: { page, heading: h }, score: 5 });
    }
  }
  return hits
    .sort((a, b) => b.score - a.score)
    .slice(0, limit)
    .map((h) => h.hit);
}

/** Previous and next page in reading order. */
export function neighbours(pages: DocPage[], slug: string) {
  const list = ordered(pages);
  const i = list.findIndex((p) => p.slug === slug);
  return {
    prev: i > 0 ? list[i - 1] : undefined,
    next: i >= 0 && i < list.length - 1 ? list[i + 1] : undefined,
  };
}
