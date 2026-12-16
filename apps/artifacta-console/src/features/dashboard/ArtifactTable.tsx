import { useMemo, useState } from "react";
import { VisChip } from "../../components/Chip";
import { Icon } from "../../components/Icon";
import { viewerHref, type RowActions } from "./ArtifactCard";
import {
  canUploadVersion,
  filterRows,
  kindLabel,
  pageWindow,
  paginate,
  sortRows,
  store,
  type Row,
  type Scope,
  type SortDir,
  type SortKey,
} from "./library";
import s from "./Dashboard.module.css";

const SECTION_LABEL: Record<Row["section"], string> = {
  mine: "Mine",
  shared: "Shared",
  org: "Org",
};
const COLS: { key: SortKey; label: string; hideSm?: boolean }[] = [
  { key: "section", label: "Type" },
  { key: "title", label: "Title" },
  { key: "visibility", label: "Access" },
  { key: "kind", label: "Kind", hideSm: true },
  { key: "version", label: "Ver", hideSm: true },
  { key: "created", label: "Created", hideSm: true },
];

export function ArtifactTable({
  rows,
  scope,
  q,
  ...actions
}: { rows: Row[]; scope: Scope; q: string } & RowActions) {
  const [sortKey, setSortKey] = useState<SortKey>(
    () => (store.get("sortKey", "created") as SortKey) || "created",
  );
  const [sortDir, setSortDir] = useState<SortDir>(() =>
    store.get("sortDir", "desc") === "asc" ? "asc" : "desc",
  );
  const [pageSize, setPageSize] = useState(
    () => parseInt(store.get("perPage", "12"), 10) || 0,
  );
  const [page, setPage] = useState(1);
  const [f, setF] = useState({ title: "", visibility: "all", kind: "all" });

  const kinds = useMemo(
    () => Array.from(new Set(rows.map((r) => kindLabel(r.contentType)))).sort(),
    [rows],
  );
  const list = useMemo(
    () => sortRows(filterRows(rows, scope, q, f), sortKey, sortDir),
    [rows, scope, q, f, sortKey, sortDir],
  );
  const pg = paginate(list, page, pageSize);

  const sortBy = (k: SortKey) => {
    const dir: SortDir =
      sortKey === k
        ? sortDir === "asc"
          ? "desc"
          : "asc"
        : k === "created" || k === "version"
          ? "desc"
          : "asc";
    setSortKey(k);
    setSortDir(dir);
    store.set("sortKey", k);
    store.set("sortDir", dir);
  };
  const setFilter = (k: keyof typeof f, v: string) => {
    setF({ ...f, [k]: v });
    setPage(1);
  };

  return (
    <div className={s.tableWrap}>
      <div className={s.tableScroll}>
        <table className={s.table}>
          <thead>
            <tr>
              {COLS.map((c) => (
                <th
                  key={c.key}
                  className={c.hideSm ? s.hideSm : undefined}
                  aria-sort={
                    sortKey === c.key
                      ? sortDir === "asc"
                        ? "ascending"
                        : "descending"
                      : undefined
                  }
                >
                  <button
                    type="button"
                    className={s.sortBtn}
                    onClick={() => sortBy(c.key)}
                  >
                    {c.label}{" "}
                    <span aria-hidden="true">
                      {sortKey === c.key
                        ? sortDir === "asc"
                          ? "▲"
                          : "▼"
                        : "↕"}
                    </span>
                  </button>
                </th>
              ))}
              <th className={s.actCol}>
                <span className="sr-only">Actions</span>
              </th>
            </tr>
            <tr className={s.filters}>
              <th />
              <th>
                <input
                  aria-label="Filter by title"
                  placeholder="Filter…"
                  value={f.title}
                  onChange={(e) => setFilter("title", e.target.value)}
                />
              </th>
              <th>
                <select
                  aria-label="Filter by access"
                  value={f.visibility}
                  onChange={(e) => setFilter("visibility", e.target.value)}
                >
                  <option value="all">All</option>
                  <option value="private">Private</option>
                  <option value="invited">Invited</option>
                  <option value="org">Org</option>
                  <option value="link">Link</option>
                </select>
              </th>
              <th className={s.hideSm}>
                <select
                  aria-label="Filter by kind"
                  value={f.kind}
                  onChange={(e) => setFilter("kind", e.target.value)}
                >
                  <option value="all">All</option>
                  {kinds.map((k) => (
                    <option key={k} value={k}>
                      {k}
                    </option>
                  ))}
                </select>
              </th>
              <th className={s.hideSm} />
              <th className={s.hideSm} />
              <th />
            </tr>
          </thead>
          <tbody>
            {pg.items.length === 0 ? (
              <tr>
                <td colSpan={7} className={s.tableEmpty}>
                  No artifacts match these filters.
                </td>
              </tr>
            ) : (
              pg.items.map((a) => (
                <tr key={a.section + a.slug}>
                  <td>
                    <span className={s.section}>
                      {SECTION_LABEL[a.section]}
                    </span>
                  </td>
                  <td className={s.titleCell}>
                    <a href={viewerHref(a.slug)} className={s.rowTitle}>
                      {a.title || a.slug}
                    </a>
                    <span className={s.rowSlug}>/a/{a.slug}</span>
                    {a.description && (
                      <span className={s.rowDesc}>{a.description}</span>
                    )}
                    {!a.isOwner && a.ownerEmail && (
                      <span className={s.rowDesc}>owned by {a.ownerEmail}</span>
                    )}
                  </td>
                  <td>
                    <VisChip vis={a.visibility} orgName={actions.orgName} />
                  </td>
                  <td className={s.hideSm}>
                    <span className={s.kind}>{kindLabel(a.contentType)}</span>
                  </td>
                  <td className={`${s.hideSm} mono`}>
                    {a.latestVersion > 0 ? `v${a.latestVersion}` : "—"}
                  </td>
                  <td className={s.hideSm}>
                    {a.createdAt ? a.createdAt.slice(0, 10) : "—"}
                  </td>
                  <td className={s.actCol}>
                    <span className={s.rowActs}>
                      {a.isOwner && (
                        <button
                          type="button"
                          className={s.act}
                          aria-label={`Share ${a.title}`}
                          title="Share"
                          onClick={() => actions.onShare(a)}
                        >
                          <Icon name="share" size={14} />
                        </button>
                      )}
                      {canUploadVersion(a, actions.uploadEnabled) && (
                        <button
                          type="button"
                          className={s.act}
                          aria-label={`Upload a new version of ${a.title}`}
                          title="Upload a new version"
                          onClick={() => actions.onNewVersion(a)}
                        >
                          <Icon name="upload" size={14} />
                        </button>
                      )}
                      <button
                        type="button"
                        className={s.act}
                        aria-label={`Copy link to ${a.title}`}
                        title="Copy link"
                        onClick={() => actions.onCopy(a)}
                      >
                        <Icon name="link" size={14} />
                      </button>
                    </span>
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
      <div className={s.pager}>
        <span>
          {list.length === 0
            ? "No artifacts"
            : pageSize === 0
              ? `${list.length} artifacts`
              : `${pg.from}–${pg.from + pg.items.length - 1} of ${list.length}`}
        </span>
        <span className={s.pagerRight}>
          <label className={s.perPage}>
            Per page
            <select
              value={String(pageSize)}
              onChange={(e) => {
                const n = parseInt(e.target.value, 10) || 0;
                setPageSize(n);
                store.set("perPage", String(n));
                setPage(1);
              }}
            >
              <option value="12">12</option>
              <option value="24">24</option>
              <option value="48">48</option>
              <option value="0">All</option>
            </select>
          </label>
          {pg.pages > 1 && pageSize > 0 && (
            <nav aria-label="Pages" className={s.pages}>
              <button
                type="button"
                disabled={pg.page <= 1}
                onClick={() => setPage(pg.page - 1)}
                aria-label="Previous page"
              >
                ‹
              </button>
              {pageWindow(pg.page, pg.pages).map((n, i) =>
                n === "…" ? (
                  <span key={"e" + i}>…</span>
                ) : (
                  <button
                    type="button"
                    key={n}
                    aria-current={n === pg.page ? "page" : undefined}
                    onClick={() => setPage(n)}
                  >
                    {n}
                  </button>
                ),
              )}
              <button
                type="button"
                disabled={pg.page >= pg.pages}
                onClick={() => setPage(pg.page + 1)}
                aria-label="Next page"
              >
                ›
              </button>
            </nav>
          )}
        </span>
      </div>
    </div>
  );
}
