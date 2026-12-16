import { useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import s from "./Docs.module.css";

/*
 * Renders build-time marked tokens (vite.docs.ts) as React elements. Every
 * string goes through React's text escaping; raw HTML tokens are shown as text,
 * and only http(s), root-relative and #fragment links become links.
 */

type Tok = {
  type: string;
  text?: string;
  tokens?: Tok[];
  depth?: number;
  id?: string;
  lang?: string;
  href?: string;
  title?: string | null;
  ordered?: boolean;
  start?: number | "";
  items?: Tok[];
  header?: { tokens: Tok[]; align?: string | null }[];
  rows?: { tokens: Tok[]; align?: string | null }[][];
  align?: (string | null)[];
};

/** Replaces {{ORIGIN}} with this deployment's URL. */
export function withOrigin(v: string, origin: string): string {
  return v.split("{{ORIGIN}}").join(origin);
}

export function safeHref(
  href: string,
): "internal" | "external" | "fragment" | null {
  const h = href.trim();
  if (h.startsWith("#")) return "fragment";
  if (h.startsWith("/") && !h.startsWith("//")) return "internal";
  if (/^https?:\/\//i.test(h)) return "external";
  return null;
}

export function DocsMarkdown({
  tokens,
  origin,
}: {
  tokens: unknown[];
  origin: string;
}) {
  return <>{blocks(tokens as Tok[], origin)}</>;
}

function blocks(tokens: Tok[] | undefined, origin: string): ReactNode[] {
  return (tokens ?? []).map((t, i) => block(t, i, origin));
}

function block(t: Tok, key: number, o: string): ReactNode {
  switch (t.type) {
    case "space":
      return null;
    case "heading": {
      const kids = inline(t.tokens, o);
      if (t.depth === 2)
        return (
          <h2 key={key} id={t.id} className={s.h2}>
            <a
              href={`#${t.id}`}
              className={s.anchor}
              aria-hidden="true"
              tabIndex={-1}
            >
              #
            </a>
            {kids}
          </h2>
        );
      if (t.depth === 3)
        return (
          <h3 key={key} id={t.id} className={s.h3}>
            {kids}
          </h3>
        );
      return (
        <h4 key={key} id={t.id} className={s.h4}>
          {kids}
        </h4>
      );
    }
    case "paragraph":
      return <p key={key}>{inline(t.tokens, o)}</p>;
    case "text":
      // Block-level text (inside tight list items) may carry inline tokens.
      return (
        <span key={key}>
          {t.tokens ? inline(t.tokens, o) : withOrigin(t.text ?? "", o)}
        </span>
      );
    case "list": {
      const items = (t.items ?? []).map((it, i) => (
        <li key={i}>{blocks(it.tokens, o)}</li>
      ));
      return t.ordered ? (
        <ol
          key={key}
          start={
            typeof t.start === "number" && t.start !== 1 ? t.start : undefined
          }
        >
          {items}
        </ol>
      ) : (
        <ul key={key}>{items}</ul>
      );
    }
    case "code":
      return (
        <CodeBlock key={key} code={withOrigin(t.text ?? "", o)} lang={t.lang} />
      );
    case "blockquote": {
      const first = t.tokens?.[0]?.tokens?.[0];
      const warn =
        first?.type === "strong" &&
        /^warning/i.test(first.tokens?.[0]?.text ?? "");
      return (
        <aside key={key} className={`${s.callout} ${warn ? s.warn : ""}`}>
          {blocks(t.tokens, o)}
        </aside>
      );
    }
    case "table":
      return (
        <div key={key} className={s.tableWrap}>
          <table>
            <thead>
              <tr>
                {(t.header ?? []).map((c, i) => (
                  <th key={i} style={align(t.align?.[i])}>
                    {inline(c.tokens, o)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {(t.rows ?? []).map((r, i) => (
                <tr key={i}>
                  {r.map((c, j) => (
                    <td key={j} style={align(t.align?.[j])}>
                      {inline(c.tokens, o)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      );
    case "hr":
      return <hr key={key} />;
    default:
      // html and anything unexpected: shown as text, never as markup.
      return t.text ? <p key={key}>{withOrigin(t.text, o)}</p> : null;
  }
}

function align(a?: string | null): React.CSSProperties | undefined {
  return a === "center" || a === "right" ? { textAlign: a } : undefined;
}

function inline(tokens: Tok[] | undefined, o: string): ReactNode[] {
  return (tokens ?? []).map((t, i) => {
    switch (t.type) {
      case "strong":
        return <strong key={i}>{inline(t.tokens, o)}</strong>;
      case "em":
        return <em key={i}>{inline(t.tokens, o)}</em>;
      case "del":
        return <del key={i}>{inline(t.tokens, o)}</del>;
      case "codespan":
        return <code key={i}>{withOrigin(t.text ?? "", o)}</code>;
      case "br":
        return <br key={i} />;
      case "link": {
        const href = withOrigin(t.href ?? "", o);
        const kind = safeHref(href);
        const kids = inline(t.tokens, o);
        if (kind === "internal" && href.startsWith("/docs"))
          return (
            <Link key={i} to={href}>
              {kids}
            </Link>
          );
        if (kind === "internal" || kind === "fragment")
          return (
            <a key={i} href={href}>
              {kids}
            </a>
          );
        if (kind === "external")
          return (
            <a key={i} href={href} target="_blank" rel="noopener noreferrer">
              {kids}
            </a>
          );
        return <span key={i}>{kids}</span>;
      }
      case "text":
        return t.tokens ? (
          <span key={i}>{inline(t.tokens, o)}</span>
        ) : (
          withOrigin(t.text ?? "", o)
        );
      default:
        // escape, html, image and others: their text, escaped by React.
        return withOrigin(t.text ?? "", o);
    }
  });
}

function CodeBlock({ code, lang }: { code: string; lang?: string }) {
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(code);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      /* clipboard blocked: the text is still selectable */
    }
  };
  return (
    <div className={s.code}>
      <div className={s.codeBar}>
        <span>{lang || "text"}</span>
        <button type="button" onClick={copy} aria-label="Copy code">
          {copied ? "Copied" : "Copy"}
        </button>
      </div>
      <pre>
        <code>{code}</code>
      </pre>
    </div>
  );
}
