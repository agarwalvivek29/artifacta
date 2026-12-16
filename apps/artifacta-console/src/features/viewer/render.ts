// Which renderer a version gets (spec 46, R11). Only the two types that are
// broken in the legacy viewer change; everything else keeps the HTML srcdoc path.
export type RenderKind = "image" | "pdf" | "html";

const IMAGE = /^image\/(png|jpeg|gif|webp|svg\+xml)\b/i;

export function renderKind(contentType: string | undefined): RenderKind {
  const ct = (contentType || "").trim().toLowerCase();
  if (IMAGE.test(ct)) return "image";
  if (ct.startsWith("application/pdf")) return "pdf";
  return "html";
}

/** True when the page was served by the server's viewer route (and so carries
 * the viewer CSP). A client-side navigation would keep the dashboard's strict
 * CSP, under which an artifact's inline scripts cannot run. */
export function servedAsViewerPage(doc: Document = document): boolean {
  return (
    doc.querySelector('meta[name="artifacta-page"][content="viewer"]') !== null
  );
}

const esc = (s: string) =>
  s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");

/** Splits one CSV line, honouring double-quoted fields with "" escapes. */
function csvRow(line: string): string[] {
  const out: string[] = [];
  let cur = "";
  let quoted = false;
  for (let i = 0; i < line.length; i++) {
    const c = line[i];
    if (quoted) {
      if (c === '"' && line[i + 1] === '"') {
        cur += '"';
        i++;
      } else if (c === '"') quoted = false;
      else cur += c;
    } else if (c === '"') quoted = true;
    else if (c === ",") {
      out.push(cur);
      cur = "";
    } else cur += c;
  }
  out.push(cur);
  return out;
}

const SHELL =
  "<style>body{margin:0;padding:24px;font:14px/1.5 system-ui,sans-serif;color:#1E1A16;background:#fff}" +
  "pre{margin:0;font:13px/1.6 ui-monospace,monospace;white-space:pre-wrap;word-break:break-word}" +
  "table{border-collapse:collapse;font-variant-numeric:tabular-nums}th,td{padding:6px 12px;border-bottom:1px solid #EFEBE5;text-align:left;white-space:nowrap}" +
  "th{position:sticky;top:0;background:#FBFAF7;font-weight:600;font-size:12.5px;border-bottom:1px solid #E7E2DA}</style>";

/**
 * Turns a version's bytes into the HTML the sandboxed frame shows. HTML (and
 * Markdown, which the server stores rendered) passes through; CSV becomes a
 * table; any other text is shown escaped in a <pre>, never parsed as markup.
 */
export function frameHTML(body: string, contentType: string | null): string {
  const ct = (contentType || "").toLowerCase();
  if (ct === "" || ct.includes("text/html")) return body;
  if (ct.includes("text/csv")) {
    const rows = body
      .replace(/\r\n?/g, "\n")
      .split("\n")
      .filter((l) => l.trim() !== "")
      .map(csvRow);
    const [head = [], ...rest] = rows;
    const th = head.map((c) => `<th>${esc(c)}</th>`).join("");
    const trs = rest
      .map((r) => `<tr>${r.map((c) => `<td>${esc(c)}</td>`).join("")}</tr>`)
      .join("");
    return `${SHELL}<table><thead><tr>${th}</tr></thead><tbody>${trs}</tbody></table>`;
  }
  return `${SHELL}<pre>${esc(body)}</pre>`;
}
