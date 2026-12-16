import { useEffect, useRef, useState } from "react";
import { rawURL } from "../../api/artifacts";
// Built by `vite build -c vite.pdf.config.ts`; loaded only for PDF artifacts
// (this whole module is a lazy chunk).
import pdfViewerSource from "../../../build-pdf/pdf-viewer.js?raw";
import s from "./Viewer.module.css";

const SANDBOX =
  "allow-scripts allow-forms allow-popups allow-popups-to-escape-sandbox";

function pdfDocument(): string {
  // The closing tag is split so the inlined source can never end the script.
  const safe = pdfViewerSource.replace(/<\/script/gi, "<\\/script");
  return (
    "<!doctype html><html><head><meta charset=utf-8><style>" +
    "html,body{margin:0;background:#ece8e1}#pages{display:flex;flex-direction:column;align-items:center;gap:16px;padding:24px 16px}" +
    "canvas{max-width:100%;height:auto;background:#fff;box-shadow:0 1px 3px rgba(0,0,0,.15),0 12px 30px -18px rgba(0,0,0,.35)}" +
    "</style></head><body><div id=pages></div><script>" +
    safe +
    "</scr" +
    "ipt></body></html>"
  );
}

type State = "loading" | "rendering" | "done" | "denied" | "error";

/** Renders a PDF version inside the sandbox. The bytes are fetched once by the
 * console (one VIEW audit row) and handed to the frame over postMessage. */
export default function PdfFrame({
  slug,
  version,
  title,
}: {
  slug: string;
  version: number;
  title: string;
}) {
  const frameRef = useRef<HTMLIFrameElement>(null);
  const bytes = useRef<ArrayBuffer | null>(null);
  const requested = useRef<string | null>(null);
  const [state, setState] = useState<State>("loading");

  useEffect(() => {
    const key = `${slug}@${version}`;
    if (requested.current === key) return;
    requested.current = key;
    setState("loading");
    fetch(rawURL(slug, version), { credentials: "same-origin" })
      .then(async (res) => {
        if (requested.current !== key) return;
        if (!res.ok) return setState(res.status === 404 ? "denied" : "error");
        bytes.current = await res.arrayBuffer();
        setState("rendering");
      })
      .catch(() => requested.current === key && setState("error"));
  }, [slug, version]);

  useEffect(() => {
    const onMsg = (e: MessageEvent) => {
      if (!frameRef.current || e.source !== frameRef.current.contentWindow)
        return;
      const d = e.data as { source?: string; type?: string } | null;
      if (!d || d.source !== "artifacta") return;
      if (d.type === "pdf-ready" && bytes.current) {
        const copy = bytes.current.slice(0);
        frameRef.current.contentWindow?.postMessage(
          { source: "artifacta", type: "pdf-bytes", data: copy },
          "*",
          [copy],
        );
      } else if (d.type === "pdf-rendered") setState("done");
      else if (d.type === "pdf-error") setState("error");
    };
    window.addEventListener("message", onMsg);
    return () => window.removeEventListener("message", onMsg);
  }, []);

  return (
    <div className={s.frameWrap}>
      {(state === "rendering" || state === "done") && (
        <iframe
          ref={frameRef}
          className={s.frame}
          sandbox={SANDBOX}
          referrerPolicy="no-referrer"
          title={title || "PDF"}
          srcDoc={pdfDocument()}
        />
      )}
      {state === "loading" && <Msg title="Opening PDF…" />}
      {state === "denied" && (
        <Msg
          title="This version isn’t available"
          text="It may have been removed, or your access changed."
        />
      )}
      {state === "error" && (
        <Msg
          title="Couldn’t display this PDF"
          text="Download it from the link to view it in your PDF reader."
          href={rawURL(slug, version)}
        />
      )}
    </div>
  );
}

function Msg({
  title,
  text,
  href,
}: {
  title: string;
  text?: string;
  href?: string;
}) {
  return (
    <div className={s.panel} role="status">
      <h2>{title}</h2>
      {text && <p>{text}</p>}
      {href && (
        <p>
          <a href={href} download>
            Download PDF
          </a>
        </p>
      )}
    </div>
  );
}
