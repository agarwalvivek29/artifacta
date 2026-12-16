import { create } from "@bufbuild/protobuf";
import {
  LibraryItemSchema,
  LibraryResponseSchema,
  type LibraryItem,
} from "@artifacta/schema/artifacta/v1/console_pb";
import {
  canUploadVersion,
  filterRows,
  flatten,
  kindLabel,
  pageWindow,
  paginate,
  relativeTime,
  sortRows,
} from "./library";

type ItemFields = Partial<
  Pick<
    LibraryItem,
    | "slug"
    | "title"
    | "description"
    | "visibility"
    | "contentType"
    | "createdAt"
    | "isOwner"
    | "viaUpload"
  >
>;
const item = (o: ItemFields) =>
  create(LibraryItemSchema, {
    slug: "s",
    title: "T",
    visibility: "private",
    contentType: "text/html",
    createdAt: "2026-11-01T00:00:00Z",
    ...o,
  });

const lib = create(LibraryResponseSchema, {
  mine: [
    item({
      slug: "a",
      title: "Q3 pricing",
      createdAt: "2026-11-03T00:00:00Z",
      isOwner: true,
      viaUpload: true,
    }),
  ],
  shared: [
    item({
      slug: "b",
      title: "Launch plan",
      description: "india corridor",
      visibility: "invited",
      createdAt: "2026-11-02T00:00:00Z",
    }),
  ],
  org: [
    item({
      slug: "c",
      title: "AWS costs",
      visibility: "org",
      contentType: "application/pdf",
      createdAt: "2026-11-01T00:00:00Z",
    }),
  ],
});

describe("dashboard library logic", () => {
  const rows = flatten(lib);

  it("tags each artifact with its section", () => {
    expect(rows.map((r) => `${r.slug}:${r.section}`)).toEqual([
      "a:mine",
      "b:shared",
      "c:org",
    ]);
  });

  it("filters by scope and searches title, slug and description", () => {
    expect(filterRows(rows, "shared", "").map((r) => r.slug)).toEqual(["b"]);
    expect(filterRows(rows, "all", "INDIA").map((r) => r.slug)).toEqual(["b"]);
    expect(filterRows(rows, "all", "c").map((r) => r.slug)).toContain("c");
    expect(filterRows(rows, "mine", "launch")).toEqual([]);
  });

  it("applies list column filters", () => {
    expect(
      filterRows(rows, "all", "", { visibility: "org" }).map((r) => r.slug),
    ).toEqual(["c"]);
    expect(
      filterRows(rows, "all", "", { kind: "pdf" }).map((r) => r.slug),
    ).toEqual(["c"]);
    expect(
      filterRows(rows, "all", "", { title: "pricing" }).map((r) => r.slug),
    ).toEqual(["a"]);
  });

  it("sorts newest first by default and breaks ties by slug", () => {
    expect(sortRows(rows, "created", "desc").map((r) => r.slug)).toEqual([
      "a",
      "b",
      "c",
    ]);
    expect(sortRows(rows, "title", "asc").map((r) => r.slug)).toEqual([
      "c",
      "b",
      "a",
    ]);
    const tied = [item({ slug: "z" }), item({ slug: "y" })].map((x) => ({
      ...x,
      section: "mine" as const,
    }));
    expect(sortRows(tied, "created", "desc").map((r) => r.slug)).toEqual([
      "y",
      "z",
    ]);
  });

  it("labels kinds like the legacy dashboard", () => {
    expect(kindLabel("text/html; charset=utf-8")).toBe("html");
    expect(kindLabel("text/markdown")).toBe("markdown");
    expect(kindLabel("image/svg+xml")).toBe("svg");
    expect(kindLabel("image/png")).toBe("image");
    expect(kindLabel("application/pdf")).toBe("pdf");
    expect(kindLabel("text/csv")).toBe("csv");
    expect(kindLabel("")).toBe("file");
  });

  it("paginates and clamps the page", () => {
    const xs = Array.from({ length: 30 }, (_, i) => i);
    expect(paginate(xs, 1, 12)).toMatchObject({ page: 1, pages: 3, from: 1 });
    expect(paginate(xs, 9, 12).page).toBe(3);
    expect(paginate(xs, 1, 0).items).toHaveLength(30); // "All"
    expect(paginate([], 1, 12)).toMatchObject({ pages: 1, from: 0 });
    expect(pageWindow(6, 12)).toEqual([1, "…", 5, 6, 7, "…", 12]);
    expect(pageWindow(1, 2)).toEqual([1, 2]);
  });

  it("offers a new version only to owners of upload-created artifacts when uploads are on", () => {
    expect(canUploadVersion(rows[0], true)).toBe(true);
    expect(canUploadVersion(rows[0], false)).toBe(false);
    expect(canUploadVersion(rows[1], true)).toBe(false);
  });

  it("formats relative times", () => {
    const now = Date.parse("2026-11-03T12:00:00Z");
    expect(relativeTime("2026-11-03T11:59:30Z", now)).toBe("just now");
    expect(relativeTime("2026-11-03T10:00:00Z", now)).toBe("2h ago");
    expect(relativeTime("2026-11-02T12:00:00Z", now)).toBe("Yesterday");
    expect(relativeTime("not a date", now)).toBe("");
  });
});
