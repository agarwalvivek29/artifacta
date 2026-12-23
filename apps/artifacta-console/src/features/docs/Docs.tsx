import { useEffect, useMemo, useState } from "react";
import { Link, useLocation, useNavigate, useParams } from "react-router-dom";
import pages from "virtual:docs";
import { useMe } from "../../app/session";
import { loginURL } from "../../app/signin";
import { Icon } from "../../components/Icon";
import type { DocPage } from "../../docs/types";
import { AccountMenu, Brand } from "../shell/Header";
import { ThemeMenu } from "../shell/ThemeMenu";
import { DocsMarkdown } from "./DocsMarkdown";
import { grouped, neighbours, ordered, search } from "./pages";
import s from "./Docs.module.css";

const DEFAULT = "overview";

export default function Docs() {
  return <DocsView pages={pages} />;
}

/** The docs section at /docs and /docs/:page. Works signed out. */
export function DocsView({ pages }: { pages: DocPage[] }) {
  const { page: slug = DEFAULT } = useParams();
  const { hash } = useLocation();
  const navigate = useNavigate();
  const me = useMe();
  const [query, setQuery] = useState("");
  const origin = typeof window !== "undefined" ? window.location.origin : "";

  const page = pages.find((p) => p.slug === slug);
  const groups = useMemo(() => grouped(pages), [pages]);
  const hits = useMemo(() => search(pages, query), [pages, query]);
  const { prev, next } = neighbours(pages, slug);

  useEffect(() => {
    document.title = `${page ? page.title : "Page not found"} · Docs · ArtifactA`;
  }, [page]);

  // New page: top, or the #heading in the link.
  useEffect(() => {
    const id = decodeURIComponent(hash.slice(1));
    const el = id ? document.getElementById(id) : null;
    if (el) el.scrollIntoView();
    else window.scrollTo(0, 0);
  }, [slug, hash]);

  return (
    <div className={s.page}>
      <header className={s.header}>
        <div className={s.headLeft}>
          <Brand />
          <span className={s.sep} aria-hidden="true">
            /
          </span>
          <Link to="/docs" className={s.docsHome}>
            Docs
          </Link>
        </div>
        <div className={s.headRight}>
          {me.data ? (
            <>
              <Link to="/" className={s.headLink}>
                Dashboard
              </Link>
              <AccountMenu me={me.data} />
            </>
          ) : (
            <>
              <ThemeMenu />
              {me.data === null && (
                <a className={s.headLink} href={loginURL()}>
                  Sign in
                </a>
              )}
            </>
          )}
        </div>
      </header>

      <div className={s.layout}>
        <nav className={s.side} aria-label="Docs">
          <label className={s.search}>
            <Icon name="search" size={15} />
            <span className="sr-only">Search the docs</span>
            <input
              type="search"
              placeholder="Search the docs"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
          </label>
          {query.trim() ? (
            <div
              className={s.results}
              role="region"
              aria-label="Search results"
            >
              {hits.length === 0 && (
                <p className={s.none}>Nothing matches “{query}”.</p>
              )}
              <ul>
                {hits.map((h, i) => (
                  <li key={i}>
                    <Link
                      to={`/docs/${h.page.slug}${h.heading ? `#${h.heading.id}` : ""}`}
                      onClick={() => setQuery("")}
                    >
                      <span className={s.hitTitle}>
                        {h.heading ? h.heading.text : h.page.title}
                      </span>
                      <span className={s.hitWhere}>
                        {h.heading ? h.page.title : h.page.section}
                      </span>
                    </Link>
                  </li>
                ))}
              </ul>
            </div>
          ) : (
            <>
              <label className={s.picker}>
                <span className="sr-only">Go to page</span>
                <select
                  value={page ? page.slug : ""}
                  onChange={(e) => navigate(`/docs/${e.target.value}`)}
                >
                  {!page && <option value="">Choose a page</option>}
                  {groups.map((g) => (
                    <optgroup key={g.section} label={g.section}>
                      {g.pages.map((p) => (
                        <option key={p.slug} value={p.slug}>
                          {p.title}
                        </option>
                      ))}
                    </optgroup>
                  ))}
                </select>
              </label>
              <div className={s.tree}>
                {groups.map((g) => (
                  <div key={g.section} className={s.group}>
                    <h2>{g.section}</h2>
                    <ul>
                      {g.pages.map((p) => (
                        <li key={p.slug}>
                          <Link
                            to={`/docs/${p.slug}`}
                            aria-current={p.slug === slug ? "page" : undefined}
                          >
                            {p.title}
                          </Link>
                        </li>
                      ))}
                    </ul>
                  </div>
                ))}
              </div>
            </>
          )}
        </nav>

        <main className={s.main}>
          {page ? (
            <article className={s.article}>
              <div className={s.eyebrow}>{page.section}</div>
              <h1 className={s.title}>{page.title}</h1>
              <p className={s.summary}>{page.summary}</p>
              <div className={s.prose}>
                <DocsMarkdown tokens={page.tokens} origin={origin} />
              </div>
              <nav className={s.pager} aria-label="More docs">
                {prev ? (
                  <Link to={`/docs/${prev.slug}`} className={s.prev}>
                    <span>Previous</span>
                    {prev.title}
                  </Link>
                ) : (
                  <span />
                )}
                {next && (
                  <Link to={`/docs/${next.slug}`} className={s.next}>
                    <span>Next</span>
                    {next.title}
                  </Link>
                )}
              </nav>
            </article>
          ) : (
            <article className={s.article}>
              <h1 className={s.title}>Page not found</h1>
              <p className={s.summary}>
                There is no docs page called “{slug}”. Try one of these:
              </p>
              <ul className={s.notFound}>
                {ordered(pages)
                  .slice(0, 6)
                  .map((p) => (
                    <li key={p.slug}>
                      <Link to={`/docs/${p.slug}`}>{p.title}</Link>
                    </li>
                  ))}
              </ul>
            </article>
          )}
        </main>

        {page && page.headings.length > 1 && (
          <nav className={s.toc} aria-label="On this page">
            <h2>On this page</h2>
            <ul>
              {page.headings.map((h) => (
                <li key={h.id} className={h.depth === 3 ? s.tocSub : undefined}>
                  <a href={`#${h.id}`}>{h.text}</a>
                </li>
              ))}
            </ul>
          </nav>
        )}
      </div>
    </div>
  );
}
