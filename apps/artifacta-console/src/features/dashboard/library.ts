import type {
  LibraryItem,
  LibraryResponse,
} from "@artifacta/schema/artifacta/v1/console_pb";

// Pure dashboard logic (filtering, sorting, paging), kept out of components so
// it is unit-tested directly. Behaviour mirrors the legacy dashboard controller.

export type Section = "mine" | "shared" | "org";
export type Scope = "all" | Section;
export type Row = LibraryItem & { section: Section };

export function flatten(lib: LibraryResponse): Row[] {
  return [
    ...lib.mine.map((a) => ({ ...a, section: "mine" as const })),
    ...lib.shared.map((a) => ({ ...a, section: "shared" as const })),
    ...lib.org.map((a) => ({ ...a, section: "org" as const })),
  ];
}

export function kindLabel(ct: string): string {
  const c = (ct || "").toLowerCase();
  if (c.includes("markdown")) return "markdown";
  if (c.includes("svg")) return "svg";
  if (c.startsWith("image/")) return "image";
  if (c.includes("pdf")) return "pdf";
  if (c.includes("html")) return "html";
  return c.split(";")[0].split("/").pop() || "file";
}

export function matchesSearch(a: Row, q: string): boolean {
  if (!q) return true;
  const n = q.toLowerCase();
  return (
    a.title.toLowerCase().includes(n) ||
    a.slug.toLowerCase().includes(n) ||
    a.description.toLowerCase().includes(n)
  );
}

export type SortKey =
  "section" | "title" | "visibility" | "kind" | "version" | "created";
export type SortDir = "asc" | "desc";
export type ListFilters = {
  section: Scope;
  title: string;
  visibility: string;
  kind: string;
};

const getters: Record<SortKey, (a: Row) => string | number> = {
  section: (a) => a.section,
  title: (a) => a.title.toLowerCase(),
  visibility: (a) => a.visibility,
  kind: (a) => kindLabel(a.contentType),
  version: (a) => a.latestVersion,
  created: (a) => a.createdAt,
};

/** Newest first by default; ties broken by slug so order is stable. */
export function sortRows(rows: Row[], key: SortKey, dir: SortDir): Row[] {
  const g = getters[key] ?? getters.created;
  const m = dir === "asc" ? 1 : -1;
  return [...rows].sort((x, y) => {
    const a = g(x);
    const b = g(y);
    if (a < b) return -1 * m;
    if (a > b) return 1 * m;
    return x.slug < y.slug ? -1 : 1;
  });
}

export function filterRows(
  rows: Row[],
  scope: Scope,
  q: string,
  f?: Partial<ListFilters>,
): Row[] {
  return rows.filter((a) => {
    if (scope !== "all" && a.section !== scope) return false;
    if (
      f?.visibility &&
      f.visibility !== "all" &&
      a.visibility !== f.visibility
    )
      return false;
    if (f?.kind && f.kind !== "all" && kindLabel(a.contentType) !== f.kind)
      return false;
    if (f?.title && !a.title.toLowerCase().includes(f.title.toLowerCase()))
      return false;
    return matchesSearch(a, q);
  });
}

/** Page slice; pageSize 0 means "all". Clamps the page into range. */
export function paginate<T>(items: T[], page: number, pageSize: number) {
  const size = pageSize > 0 ? pageSize : Math.max(items.length, 1);
  const pages = Math.max(1, Math.ceil(items.length / size));
  const p = Math.min(Math.max(1, page), pages);
  return {
    page: p,
    pages,
    items: items.slice((p - 1) * size, (p - 1) * size + size),
    from: items.length ? (p - 1) * size + 1 : 0,
  };
}

/** Compact page list with ellipses: 1 … 4 5 6 … 12 */
export function pageWindow(cur: number, pages: number): (number | "…")[] {
  const out: (number | "…")[] = [1];
  const lo = Math.max(2, cur - 1);
  const hi = Math.min(pages - 1, cur + 1);
  if (lo > 2) out.push("…");
  for (let i = lo; i <= hi; i++) out.push(i);
  if (hi < pages - 1) out.push("…");
  if (pages > 1) out.push(pages);
  return out;
}

export function relativeTime(iso: string, now = Date.now()): string {
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return "";
  const s = Math.round((now - t) / 1000);
  if (s < 60) return "just now";
  const m = Math.round(s / 60);
  if (m < 60) return `${m}m ago`;
  const h = Math.round(m / 60);
  if (h < 24) return `${h}h ago`;
  const d = Math.round(h / 24);
  if (d === 1) return "Yesterday";
  if (d < 30) return `${d}d ago`;
  return new Date(t).toLocaleDateString(undefined, {
    month: "short",
    day: "numeric",
    year: "numeric",
  });
}

/** Versions can only be uploaded from the browser for upload-created artifacts
 * the caller owns, when the operator enabled the upload UI (ADR-0024). */
export const canUploadVersion = (a: Row, uploadEnabled: boolean) =>
  uploadEnabled && a.isOwner && a.viaUpload;

export const store = {
  get(key: string, fallback: string): string {
    try {
      return window.localStorage.getItem("artifacta.dash." + key) ?? fallback;
    } catch {
      return fallback;
    }
  },
  set(key: string, value: string): void {
    try {
      window.localStorage.setItem("artifacta.dash." + key, value);
    } catch {
      /* storage unavailable */
    }
  },
};
