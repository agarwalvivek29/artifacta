import { stackCards, toThreads } from "./comments";
import { frameHTML, renderKind, servedAsViewerPage } from "./render";

describe("viewer helpers", () => {
  it("changes rendering only for images and PDFs", () => {
    expect(renderKind("image/png")).toBe("image");
    expect(renderKind("image/svg+xml")).toBe("image");
    expect(renderKind("application/pdf")).toBe("pdf");
    for (const ct of [
      "text/html; charset=utf-8",
      "text/markdown",
      "text/plain",
      "application/json",
      "text/javascript",
      "",
      undefined,
    ]) {
      expect(renderKind(ct)).toBe("html");
    }
  });

  it("shows CSV as a table and other text escaped, never as markup", () => {
    const html = frameHTML('a,b\n1,"x, <y>"\n', "text/csv; charset=utf-8");
    expect(html).toContain("<th>a</th><th>b</th>");
    expect(html).toContain("<td>x, &lt;y&gt;</td>");
    expect(frameHTML("<script>x</script>", "application/json")).toContain(
      "<pre>&lt;script&gt;x&lt;/script&gt;</pre>",
    );
    expect(frameHTML("<p>hi</p>", "text/html; charset=utf-8")).toBe(
      "<p>hi</p>",
    );
  });

  it("detects the server-marked viewer page", () => {
    const doc = document.implementation.createHTMLDocument("x");
    expect(servedAsViewerPage(doc)).toBe(false);
    const m = doc.createElement("meta");
    m.name = "artifacta-page";
    m.content = "viewer";
    doc.head.appendChild(m);
    expect(servedAsViewerPage(doc)).toBe(true);
  });

  it("groups replies under their thread, oldest first", () => {
    const c = (id: string, at: string, parent_id?: string) => ({
      id,
      version: 1,
      author_email: "a@b",
      body: id,
      resolved: false,
      created_at: at,
      parent_id,
    });
    const threads = toThreads([
      c("r2", "2026-01-03", "t1"),
      c("t1", "2026-01-01"),
      c("r1", "2026-01-02", "t1"),
      c("t2", "2026-01-04"),
    ]);
    expect(threads.map((t) => t.root.id)).toEqual(["t1", "t2"]);
    expect(threads[0].replies.map((r) => r.id)).toEqual(["r1", "r2"]);
  });

  it("stacks margin cards beside their anchors without overlap", () => {
    const pos = stackCards(
      [
        { id: "b", top: 110, h: 40 },
        { id: "a", top: 100, h: 160 },
        { id: "c", top: 400, h: 40 },
      ],
      null,
    );
    expect(pos.get("a")).toBe(100); // first in document order keeps its line
    expect(pos.get("b")).toBe(268); // pushed below a (100 + 160 + 8)
    expect(pos.get("c")).toBe(400); // free space: stays at its line
  });

  it("pins the active card to its anchor and moves neighbours", () => {
    const pos = stackCards(
      [
        { id: "a", top: 100, h: 40 },
        { id: "b", top: 120, h: 160 },
        { id: "c", top: 150, h: 40 },
      ],
      "b",
    );
    expect(pos.get("b")).toBe(120);
    expect(pos.get("a")).toBe(72); // moved up above b (120 - 40 - 8)
    expect(pos.get("c")).toBe(288); // below b (120 + 160 + 8)
  });
});
