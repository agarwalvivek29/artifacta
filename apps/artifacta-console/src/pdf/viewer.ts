/*
 * Sandboxed PDF viewer (spec 46, R9). Built as one self-contained IIFE
 * (vite.pdf.config.ts) and inlined into the viewer frame's srcdoc, where the
 * page is a null origin under the inherited artifact CSP: no worker, blob or
 * wasm sources are added. pdf.js therefore runs its worker code on the main
 * thread ("fake worker") from globalThis.pdfjsWorker, with eval disabled.
 *
 * Protocol: the parent posts {source:"artifacta", type:"pdf-bytes", data}
 * once; this script renders every page to a canvas and reports
 * {type:"pdf-rendered", pages} or {type:"pdf-error"}.
 */
import * as worker from "pdfjs-dist/build/pdf.worker.mjs";
import { getDocument } from "pdfjs-dist";

(globalThis as unknown as { pdfjsWorker: unknown }).pdfjsWorker = worker;

function post(type: string, extra: object = {}) {
  try {
    parent.postMessage({ source: "artifacta", type, ...extra }, "*");
  } catch {
    /* parent gone */
  }
}

async function render(data: ArrayBuffer) {
  const root = document.getElementById("pages")!;
  const doc = await getDocument({
    data: new Uint8Array(data),
    isEvalSupported: false,
    enableXfa: false,
  }).promise;
  const width = Math.min(root.clientWidth || 900, 1100);
  for (let n = 1; n <= doc.numPages; n++) {
    const page = await doc.getPage(n);
    const base = page.getViewport({ scale: 1 });
    const scale = width / base.width;
    const vp = page.getViewport({
      scale: scale * (window.devicePixelRatio || 1),
    });
    const canvas = document.createElement("canvas");
    canvas.width = Math.floor(vp.width);
    canvas.height = Math.floor(vp.height);
    canvas.style.width = `${Math.floor(base.width * scale)}px`;
    canvas.setAttribute("aria-label", `Page ${n} of ${doc.numPages}`);
    canvas.setAttribute("role", "img");
    root.appendChild(canvas);
    await page.render({ canvasContext: canvas.getContext("2d")!, viewport: vp })
      .promise;
  }
  post("pdf-rendered", { pages: doc.numPages });
}

window.addEventListener("message", (e) => {
  const d = e.data as {
    source?: string;
    type?: string;
    data?: ArrayBuffer;
  } | null;
  if (
    e.source !== parent ||
    !d ||
    d.source !== "artifacta" ||
    d.type !== "pdf-bytes" ||
    !(d.data instanceof ArrayBuffer)
  )
    return;
  render(d.data).catch(() => post("pdf-error"));
});
post("pdf-ready");
