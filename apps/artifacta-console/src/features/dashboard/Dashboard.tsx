import { useQuery } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import type { WireMe } from "../../api/wire";
import { getLibrary } from "../../api/console";
import { useConfig } from "../../app/session";
import { Button } from "../../components/Button";
import { Icon } from "../../components/Icon";
import { useToast } from "../../components/Toast";
import { ShareDialog } from "../share/ShareDialog";
import { UploadDialog } from "../upload/UploadDialog";
import { Header } from "../shell/Header";
import { ArtifactCard } from "./ArtifactCard";
import { ArtifactTable } from "./ArtifactTable";
import {
  filterRows,
  flatten,
  sortRows,
  store,
  type Row,
  type Scope,
} from "./library";
import s from "./Dashboard.module.css";

const SCOPES: {
  id: Scope;
  label: string;
  heading: string;
  sub: string;
  empty: string;
}[] = [
  {
    id: "all",
    label: "All artifacts",
    heading: "All artifacts",
    sub: "Everything you can open, newest first.",
    empty:
      "Nothing here yet. Publish one from your assistant or the CLI: artifacta publish <file>",
  },
  {
    id: "mine",
    label: "Mine",
    heading: "Mine",
    sub: "Artifacts you published, from the CLI or here.",
    empty:
      "Nothing published yet. Ship one from your assistant or the CLI: artifacta publish <file>",
  },
  {
    id: "shared",
    label: "Shared with me",
    heading: "Shared with me",
    sub: "Teammates invited you to these.",
    empty: "When a teammate grants you an artifact, it shows up here.",
  },
  {
    id: "org",
    label: "Across org",
    heading: "Across your org",
    sub: "Visible to everyone signed in to your organization.",
    empty: "Nothing is shared org-wide right now.",
  },
];

export function Dashboard({ me }: { me: WireMe }) {
  const cfg = useConfig();
  const toast = useToast();
  const lib = useQuery({ queryKey: ["library"], queryFn: getLibrary });
  const [scope, setScope] = useState<Scope>(
    () => (store.get("scope", "all") as Scope) || "all",
  );
  const [view, setView] = useState<"cards" | "list">(() =>
    store.get("view", "cards") === "list" ? "list" : "cards",
  );
  const [q, setQ] = useState("");
  const [share, setShare] = useState<string | null>(null);
  const [upload, setUpload] = useState(false);
  const [version, setVersion] = useState<{
    slug: string;
    title: string;
  } | null>(null);

  const rows = useMemo(() => (lib.data ? flatten(lib.data) : []), [lib.data]);
  const counts = useMemo(() => {
    const c: Record<Scope, number> = {
      all: rows.length,
      mine: 0,
      shared: 0,
      org: 0,
    };
    rows.forEach((r) => c[r.section]++);
    return c;
  }, [rows]);
  const cur = SCOPES.find((x) => x.id === scope) ?? SCOPES[0];
  const visible = useMemo(
    () => sortRows(filterRows(rows, scope, q.trim()), "created", "desc"),
    [rows, scope, q],
  );
  const uploadEnabled = !!cfg.data?.uploadEnabled;
  const orgName = cfg.data?.orgName || "your org";

  const pick = (id: Scope) => {
    setScope(id);
    store.set("scope", id);
  };
  const pickView = (v: "cards" | "list") => {
    setView(v);
    store.set("view", v);
  };
  const copyLink = async (a: Row) => {
    try {
      await navigator.clipboard.writeText(`${location.origin}/a/${a.slug}`);
      toast("Link copied");
    } catch {
      toast("Could not copy the link");
    }
  };
  const actions = {
    onShare: (a: Row) => setShare(a.slug),
    onCopy: copyLink,
    onNewVersion: (a: Row) => setVersion({ slug: a.slug, title: a.title }),
    uploadEnabled,
    orgName: cfg.data?.orgName,
  };

  return (
    <div className={s.page}>
      <Header
        me={me}
        onUpload={uploadEnabled ? () => setUpload(true) : undefined}
      />
      <div className={s.layout}>
        <nav aria-label="Library" className={s.side}>
          <div className={s.sideGroup}>
            <div className={s.sideLabel}>Library</div>
            {SCOPES.map((x) => (
              <button
                key={x.id}
                type="button"
                className={s.navItem}
                aria-current={scope === x.id ? "page" : undefined}
                onClick={() => pick(x.id)}
              >
                <span className={s.navLeft}>
                  <span
                    className={`${s.navDot} ${s["dot_" + x.id]}`}
                    aria-hidden="true"
                  />
                  {x.id === "org" && cfg.data?.orgName
                    ? `Across ${cfg.data.orgName}`
                    : x.label}
                </span>
                <span className={s.navCount}>
                  {lib.data ? counts[x.id] : ""}
                </span>
              </button>
            ))}
          </div>
          <div className={s.cliCard}>
            <div className={s.cliKicker}>From your terminal</div>
            <p className={s.cliText}>
              Your agent can publish here too. One command, one private link.
            </p>
            <div className={s.cliCmd}>
              <span className="mono">
                <span className={s.prompt}>$</span> artifacta publish
                ./report.html
              </span>
              <button
                type="button"
                className={s.cliCopy}
                aria-label="Copy command"
                onClick={() => {
                  navigator.clipboard
                    ?.writeText("artifacta publish ./report.html")
                    .catch(() => {});
                  toast("Command copied");
                }}
              >
                <Icon name="copy" size={13} />
              </button>
            </div>
          </div>
        </nav>

        <main className={s.main}>
          <div className={s.head}>
            <div className={s.titles}>
              <div className={s.eyebrow}>
                {cfg.data?.orgName || "ArtifactA"} /{" "}
                {cur.id === "all" ? "Library" : cur.label}
              </div>
              <h1 className={s.h1}>
                {cur.id === "org" && cfg.data?.orgName
                  ? `Across ${cfg.data.orgName}`
                  : cur.heading}
              </h1>
              <p className={s.sub}>
                {cur.id === "org"
                  ? `Visible to everyone signed in to ${orgName}.`
                  : cur.sub}
              </p>
            </div>
            <div className={s.tools}>
              <label className={s.search}>
                <span className="sr-only">Search artifacts</span>
                <Icon name="search" size={16} />
                <input
                  type="search"
                  placeholder="Search titles, links, descriptions"
                  value={q}
                  onChange={(e) => setQ(e.target.value)}
                />
              </label>
              <div role="group" aria-label="View mode" className={s.seg}>
                <button
                  type="button"
                  aria-pressed={view === "cards"}
                  onClick={() => pickView("cards")}
                >
                  <Icon name="grid" size={14} /> Cards
                </button>
                <button
                  type="button"
                  aria-pressed={view === "list"}
                  onClick={() => pickView("list")}
                >
                  <Icon name="list" size={14} /> List
                </button>
              </div>
            </div>
          </div>

          {lib.isPending && (
            <div className={s.state}>Loading your library…</div>
          )}
          {lib.isError && (
            <div className={s.state}>
              Couldn’t load your artifacts.{" "}
              <Button size="sm" onClick={() => lib.refetch()}>
                Try again
              </Button>
            </div>
          )}
          {lib.data &&
            (view === "cards" ? (
              visible.length === 0 ? (
                <div className={s.empty}>
                  {q ? "No artifacts match your search." : cur.empty}
                </div>
              ) : (
                <div className={s.grid}>
                  {visible.map((a) => (
                    <ArtifactCard key={a.section + a.slug} a={a} {...actions} />
                  ))}
                </div>
              )
            ) : (
              <ArtifactTable
                rows={rows}
                scope={scope}
                q={q.trim()}
                {...actions}
              />
            ))}
        </main>
      </div>

      <ShareDialog
        slug={share}
        open={!!share}
        onClose={() => setShare(null)}
        onChanged={() => lib.refetch()}
      />
      {uploadEnabled && (
        <UploadDialog open={upload} onClose={() => setUpload(false)} />
      )}
      {uploadEnabled && (
        <UploadDialog
          open={!!version}
          onClose={() => setVersion(null)}
          version={version ?? undefined}
        />
      )}
    </div>
  );
}
