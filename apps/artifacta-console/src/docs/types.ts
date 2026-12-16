/** A docs page compiled at build time by vite.docs.ts. */
export type DocHeading = { depth: number; text: string; id: string };

export type DocPage = {
  slug: string;
  title: string;
  section: string;
  order: number;
  summary: string;
  /** h2 and h3 headings, for "On this page" and search. */
  headings: DocHeading[];
  /** Plain text of the page, for search. */
  text: string;
  /** marked tokens without "raw"; headings carry an "id". Rendered by DocsMarkdown. */
  tokens: unknown[];
};
