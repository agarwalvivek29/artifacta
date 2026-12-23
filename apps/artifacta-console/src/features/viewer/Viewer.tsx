import { useQuery } from "@tanstack/react-query";
import {
  lazy,
  Suspense,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { useParams } from "react-router-dom";
import { getArtifact, listComments, rawURL } from "../../api/artifacts";
import { ApiError } from "../../api/client";
import { useConfig, useMe } from "../../app/session";
import { browser, loginURL, useSigninRedirect } from "../../app/signin";
import { Button } from "../../components/Button";
import { VisChip } from "../../components/Chip";
import { Icon } from "../../components/Icon";
import { Mark } from "../../components/Mark";
import { parseBridgeMessage, type LayoutItem } from "../../bridge/inject";
import { EditDialog } from "../edit/EditDialog";
import { AccountMenu } from "../shell/Header";
import { ShareDialog } from "../share/ShareDialog";
import { UploadDialog } from "../upload/UploadDialog";
import { AllComments } from "./AllComments";
import { toThreads } from "./comments";
import { InlineComments, MarginComments, type Draft } from "./MarginComments";
import c from "./Comments.module.css";
import { renderKind, servedAsViewerPage } from "./render";
import { cameFromConsole } from "./back";
import { useArtifactFrame } from "./useArtifactFrame";
import s from "./Viewer.module.css";

const PdfFrame = lazy(() => import("./PdfFrame"));

// The frame keeps the exact legacy sandbox (spec 46): scripts run in a null
// origin, never same-origin with the app; popups may escape for new-tab links.
const SANDBOX =
  "allow-scripts allow-forms allow-popups allow-popups-to-escape-sandbox";

export function Viewer() {
  const { slug = "" } = useParams();

  // An artifact must render under the viewer CSP. If we got here by client-side
  // navigation (dashboard CSP), reload so the server serves the viewer page.
  const wrongPage = !import.meta.env.DEV && !servedAsViewerPage();
  useEffect(() => {
    if (wrongPage) window.location.replace(window.location.href);
  }, [wrongPage]);

  const cfg = useConfig();
  const me = useMe();
  const meta = useQuery({
    queryKey: ["artifact", slug],
    queryFn: () => getArtifact(slug),
    retry: false,
    enabled: !wrongPage,
  });
  const latest = meta.data?.latest_version || 1;
  const [version, setVersion] = useState<number | null>(null);
  const current = version ?? (meta.data ? latest : null);
  const versionInfo = meta.data?.versions?.find((v) => v.n === current);
  const kind = renderKind(versionInfo?.content_type);

  const frame = useArtifactFrame(slug, current, !!meta.data && kind === "html");
  const comments = useQuery({
    queryKey: ["comments", slug, current],
    queryFn: () => listComments(slug, current!),
    enabled: !!meta.data && current != null,
    retry: false,
  });

  const [listOpen, setListOpen] = useState(false);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [pending, setPending] = useState<
    (Draft & { x: number; y: number }) | null
  >(null);
  const [activeId, setActiveId] = useState<string | null>(null);
  const [layout, setLayout] = useState<Map<string, LayoutItem>>(new Map());
  const [hover, setHover] = useState<{ top: number; left: number } | null>(
    null,
  );
  const narrow = useNarrow();
  const [share, setShare] = useState(false);
  const [edit, setEdit] = useState(false);
  const [newVersion, setNewVersion] = useState(false);
  const [title, setTitle] = useState<string | null>(null);

  const frameRef = useRef<HTMLIFrameElement>(null);
  const bridgeReady = useRef(false);

  const threads = useMemo(
    () => toThreads(comments.data ?? []),
    [comments.data],
  );
  // Only open discussions are painted and placed beside the text; resolved
  // ones stay reachable from the "N open" list.
  const openThreads = useMemo(
    () => threads.filter((t) => !t.root.resolved),
    [threads],
  );
  const anchors = useMemo(
    () =>
      openThreads
        .filter((t) => t.root.anchor?.quote)
        .map(({ root }) => ({
          id: root.id,
          quote: root.anchor!.quote,
          prefix: root.anchor!.prefix ?? "",
          suffix: root.anchor!.suffix ?? "",
          start: root.anchor!.start | 0,
          end: root.anchor!.end | 0,
          resolved: false,
        })),
    [openThreads],
  );
  const toFrame = useCallback((type: string, payload: object) => {
    try {
      frameRef.current?.contentWindow?.postMessage(
        { source: "artifacta", type, ...payload },
        "*",
      );
    } catch {
      /* frame not ready */
    }
  }, []);
  useEffect(() => {
    if (bridgeReady.current) toFrame("hn-anchors", { anchors });
  }, [anchors, toFrame]);
  useEffect(() => {
    toFrame("hn-active", { id: draft ? null : activeId });
    toFrame("hn-draft", { anchor: draft ? draft.anchor : null });
  }, [activeId, draft, toFrame]);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      setActiveId(null);
      setDraft(null);
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);

  useEffect(() => {
    const onMsg = (e: MessageEvent) => {
      const m = parseBridgeMessage(e, frameRef.current?.contentWindow ?? null);
      if (!m) return;
      if (m.type === "hn-ready") {
        bridgeReady.current = true;
        toFrame("hn-anchors", { anchors });
      } else if (m.type === "hn-selection") {
        const d: Draft = {
          anchor: {
            quote: m.quote,
            prefix: m.prefix,
            suffix: m.suffix,
            start: m.start,
            end: m.end,
          },
          top: m.rect.top,
          bottom: m.rect.bottom,
        };
        if (m.block) {
          setPending(null);
          setDraft(d);
          return;
        }
        const r = frameRef.current?.getBoundingClientRect();
        const x = (r?.left ?? 0) + m.rect.left;
        const y = (r?.top ?? 0) + m.rect.bottom + 8;
        setPending({
          ...d,
          x: Math.max(8, Math.min(x, window.innerWidth - 130)),
          y: Math.max(64, Math.min(y, window.innerHeight - 44)),
        });
      } else if (m.type === "hn-selection-cleared") {
        setPending(null);
      } else if (m.type === "hn-focus") {
        setDraft(null);
        setActiveId(m.id);
      } else if (m.type === "hn-layout") {
        setLayout(new Map(m.items.map((it) => [it.id, it])));
      } else if (m.type === "hn-hover") {
        setHover({ top: m.top, left: m.left });
      } else if (m.type === "hn-hover-cleared") {
        setHover(null);
      }
    };
    window.addEventListener("message", onMsg);
    return () => window.removeEventListener("message", onMsg);
  }, [anchors, toFrame]);

  const pickVersion = (n: number) => {
    bridgeReady.current = false;
    setDraft(null);
    setPending(null);
    setActiveId(null);
    setLayout(new Map());
    setVersion(n);
  };

  // The server answers 404 both for "doesn't exist" and "not yours", so a
  // signed-out viewer has to sign in before we can say it isn't available.
  const notFound = meta.error instanceof ApiError && meta.error.status === 404;
  // Only before anything has loaded: if the session ends while someone is
  // reading, leaving would throw away a comment they are writing.
  const needsSignin = notFound && !meta.data && me.data === null;
  const askSignin = useSigninRedirect(needsSignin, !!me.data);

  if (wrongPage) return null;
  const a = meta.data;
  const shownTitle = title ?? a?.title ?? "";
  if (a) document.title = `${shownTitle || slug} · ArtifactA`;
  const canComment = !!me.data;
  const placed = openThreads.filter((t) => layout.has(t.root.id));
  const showMargin =
    kind === "html" && !narrow && (placed.length > 0 || !!draft);
  const marginProps = a &&
    current != null && {
      slug,
      version: current,
      threads: openThreads,
      layout,
      activeId,
      draft,
      isOwner: a.is_owner,
      canComment,
      onActivate: (id: string | null) => {
        setDraft(null);
        setActiveId(id);
        // Bring the text into view when its discussion opens off-screen.
        const l = id ? layout.get(id) : undefined;
        const h = frameRef.current?.clientHeight ?? 0;
        if (id && l && (l.top < 0 || l.bottom > h - 160))
          toFrame("hn-scroll", { id });
      },
      onChanged: () => comments.refetch(),
      onDraftDone: (posted: boolean) => {
        setDraft(null);
        if (posted) comments.refetch();
      },
    };
  const canNewVersion = !!a && a.is_owner && a.upload_enabled && a.via_upload;

  return (
    <div className={s.page}>
      <header className={s.bar}>
        <div className={s.barLeft}>
          <a href="/" className={s.back} onClick={goBack} title="Back">
            <Icon name="back" size={16} />
            <span>Back</span>
          </a>
          <a href="/" aria-label="Back to dashboard" className={s.home}>
            <Mark />
          </a>
          <span className={s.crumb}>{cfg.data?.orgName || "ArtifactA"}</span>
          <span className={s.sep} aria-hidden="true">
            /
          </span>
          <span className={s.title}>
            {a ? shownTitle || "Untitled artifact" : ""}
          </span>
          {a?.is_owner && (
            <button
              type="button"
              className={s.pencil}
              aria-label="Edit title and description"
              title="Edit title & description"
              onClick={() => setEdit(true)}
            >
              <Icon name="pencil" size={14} />
            </button>
          )}
          {a && <VisChip vis={a.visibility} orgName={cfg.data?.orgName} />}
        </div>
        <div className={s.barRight}>
          {a && latest > 1 && (
            <label className={s.version}>
              <span>Version</span>
              <select
                value={String(current)}
                onChange={(e) => pickVersion(Number(e.target.value))}
                aria-label="Select artifact version"
              >
                {(a.versions ?? [])
                  .slice()
                  .sort((x, y) => y.n - x.n)
                  .map((v) => (
                    <option key={v.n} value={v.n}>
                      v{v.n}
                      {v.n === latest
                        ? " · latest"
                        : v.created_at
                          ? ` · ${new Date(v.created_at).toLocaleDateString()}`
                          : ""}
                    </option>
                  ))}
              </select>
            </label>
          )}
          {canNewVersion && (
            <Button
              icon={<Icon name="upload" size={14} />}
              onClick={() => setNewVersion(true)}
            >
              New version
            </Button>
          )}
          {a?.is_owner && (
            <Button
              icon={<Icon name="share" size={14} />}
              onClick={() => setShare(true)}
            >
              Share
            </Button>
          )}
          {a && (
            <Button
              icon={<Icon name="comment" size={14} />}
              aria-expanded={listOpen}
              aria-haspopup="dialog"
              data-all-comments-toggle
              onClick={() => setListOpen(!listOpen)}
            >
              {openThreads.length} open
            </Button>
          )}
          {me.data ? (
            <AccountMenu me={me.data} />
          ) : me.data === null ? (
            <a className={s.signin} href={loginURL()}>
              Sign in
            </a>
          ) : null}
        </div>
      </header>

      <div className={s.body}>
        <div className={s.stage}>
          {meta.isPending && <Panel title="Loading…" />}
          {notFound && me.isPending && <Panel title="Loading…" />}
          {needsSignin && !askSignin && (
            <Panel title="Taking you to sign in…" />
          )}
          {needsSignin && askSignin && (
            <Panel
              title="Sign in to view this artifact"
              text={
                askSignin === "signed-out"
                  ? "You signed out."
                  : "If you just signed in and came back here, check that your browser allows cookies for this site."
              }
            >
              <Button
                variant="primary"
                onClick={() => browser.leaveTo(loginURL())}
              >
                Sign in
              </Button>
            </Panel>
          )}
          {notFound && !!me.data && (
            <Panel
              title="This artifact isn’t available"
              text="It doesn’t exist, or you don’t have access. Ask the owner to share it with you."
            />
          )}
          {meta.isError && (!notFound || me.isError) && (
            <Panel
              title="Something went wrong"
              text="We couldn’t load this artifact. Try again in a moment."
            />
          )}
          {a && kind === "image" && (
            <div className={s.imageStage}>
              <img
                src={rawURL(slug, current!)}
                alt={shownTitle}
                className={s.image}
              />
            </div>
          )}
          {a && kind === "pdf" && (
            <Suspense fallback={<Panel title="Opening PDF…" />}>
              <PdfFrame slug={slug} version={current!} title={shownTitle} />
            </Suspense>
          )}
          {a && kind === "html" && (
            <div className={s.frameWrap} onMouseLeave={() => setHover(null)}>
              <div className={s.frameArea}>
                {frame.status === "loading" && <Panel title="Loading…" />}
                {frame.status === "denied" && (
                  <Panel
                    title="This version isn’t available"
                    text="It may have been removed, or your access changed."
                  />
                )}
                {frame.status === "error" && (
                  <Panel
                    title="Something went wrong"
                    text="We couldn’t load this version."
                  />
                )}
                {frame.status === "ready" && (
                  <iframe
                    ref={frameRef}
                    className={s.frame}
                    sandbox={SANDBOX}
                    referrerPolicy="no-referrer"
                    title={shownTitle || "artifact"}
                    srcDoc={frame.srcdoc}
                    onLoad={() => {
                      setPending(null);
                      setHover(null);
                    }}
                  />
                )}
                {frame.status === "ready" && canComment && hover && !draft && (
                  <button
                    type="button"
                    className={c.gutter}
                    style={{
                      top: Math.round(hover.top),
                      left: Math.max(4, Math.round(hover.left) - 34),
                    }}
                    aria-label="Comment on this block"
                    title="Comment on this block"
                    onClick={() => toFrame("hn-pick-block", {})}
                  >
                    <Icon name="comment" size={14} />
                  </button>
                )}
              </div>
              {frame.status === "ready" &&
                narrow &&
                marginProps &&
                placed.length > 0 && <InlineComments {...marginProps} />}
              {frame.status === "ready" && showMargin && marginProps && (
                <MarginComments {...marginProps} />
              )}
            </div>
          )}
        </div>
      </div>

      {listOpen && a && current != null && (
        <AllComments
          slug={slug}
          version={current}
          threads={threads}
          located={new Set(placed.map((t) => t.root.id))}
          canComment={canComment}
          onPick={(id) => {
            setListOpen(false);
            setDraft(null);
            setActiveId(id);
            toFrame("hn-scroll", { id });
          }}
          onChanged={() => comments.refetch()}
          onClose={() => setListOpen(false)}
        />
      )}

      {pending && (
        <button
          type="button"
          className={s.addComment}
          style={{ left: pending.x, top: pending.y }}
          onClick={() => {
            const { x: _x, y: _y, ...d } = pending;
            void _x;
            void _y;
            setDraft(d);
            setActiveId(null);
            setPending(null);
          }}
        >
          <Icon name="comment" size={14} /> Comment
        </button>
      )}

      {a?.is_owner && (
        <ShareDialog
          slug={slug}
          open={share}
          onClose={() => setShare(false)}
          onChanged={() => meta.refetch()}
        />
      )}
      {a?.is_owner && (
        <EditDialog
          slug={slug}
          open={edit}
          onClose={() => setEdit(false)}
          onSaved={(t) => setTitle(t)}
        />
      )}
      {canNewVersion && (
        <UploadDialog
          open={newVersion}
          onClose={() => setNewVersion(false)}
          version={{ slug, title: shownTitle }}
        />
      )}
    </div>
  );
}

/**
 * Back: return to the ArtifactA page you came from (dashboard, search, docs)
 * when there is one, else to the dashboard. A plain link underneath, so
 * opening it in a new tab still works.
 */
function goBack(e: React.MouseEvent<HTMLAnchorElement>) {
  if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
  if (cameFromConsole() && window.history.length > 1) {
    e.preventDefault();
    window.history.back();
  }
}

/** True below 1100px, where the margin folds into bubbles beside the text. */
function useNarrow() {
  const q = "(max-width: 1099px)";
  const [narrow, setNarrow] = useState(
    () => typeof window !== "undefined" && !!window.matchMedia?.(q).matches,
  );
  useEffect(() => {
    const m = window.matchMedia?.(q);
    if (!m) return;
    const on = () => setNarrow(m.matches);
    m.addEventListener("change", on);
    return () => m.removeEventListener("change", on);
  }, []);
  return narrow;
}

function Panel({
  title,
  text,
  children,
}: {
  title: string;
  text?: string;
  children?: ReactNode;
}) {
  return (
    <div className={s.panel} role="status">
      <h2>{title}</h2>
      {text && <p>{text}</p>}
      {children && <div className={s.panelAction}>{children}</div>}
    </div>
  );
}
