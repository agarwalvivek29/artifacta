import { useEffect, useRef } from "react";
import { DraftCard, Meta } from "./ThreadCard";
import type { Thread } from "./comments";
import s from "./Comments.module.css";

/**
 * The secondary list behind the header's "N open" button: every discussion on
 * this version, including page-level and resolved ones and any whose text is no
 * longer on the page, plus a composer for a comment on the whole page.
 */
export function AllComments({
  slug,
  version,
  threads,
  located,
  canComment,
  onPick,
  onChanged,
  onClose,
}: {
  slug: string;
  version: number;
  threads: Thread[];
  located: Set<string>;
  canComment: boolean;
  onPick: (id: string) => void;
  onChanged: () => void;
  onClose: () => void;
}) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const onDown = (e: MouseEvent) => {
      if (
        ref.current &&
        !ref.current.contains(e.target as Node) &&
        !(e.target as Element).closest?.("[data-all-comments-toggle]")
      )
        onClose();
    };
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [onClose]);

  const open = threads.filter((t) => !t.root.resolved);
  const resolved = threads.filter((t) => t.root.resolved);
  const row = (t: Thread) => {
    const where = t.root.anchor?.quote
      ? located.has(t.root.id)
        ? "on the page"
        : "text no longer on this version"
      : "on the whole page";
    const canJump = located.has(t.root.id);
    return (
      <li key={t.root.id}>
        <button
          type="button"
          className={s.listItem}
          disabled={!canJump}
          onClick={() => onPick(t.root.id)}
          title={canJump ? "Show beside the text" : undefined}
        >
          <Meta c={t.root} small />
          {t.root.anchor?.quote && (
            <span className={s.listQuote}>“{t.root.anchor.quote}”</span>
          )}
          <span className={s.listBody}>{t.root.body}</span>
          <span className={s.listWhere}>
            {where}
            {t.replies.length > 0
              ? ` · ${t.replies.length} ${t.replies.length === 1 ? "reply" : "replies"}`
              : ""}
          </span>
        </button>
      </li>
    );
  };

  return (
    <div
      ref={ref}
      className={s.popover}
      role="dialog"
      aria-label={`All discussions on v${version}`}
    >
      <div className={s.popHead}>
        <h2>Discussions</h2>
        <span className="mono">on v{version}</span>
      </div>
      <div className={s.popList}>
        {threads.length === 0 && (
          <p className={s.empty}>
            No comments on v{version} yet. Select text or hover a paragraph on
            the page to comment on it.{" "}
            <a href="/docs/comments">How comments work</a>
          </p>
        )}
        {open.length > 0 && <ul>{open.map(row)}</ul>}
        {resolved.length > 0 && (
          <>
            <h3 className={s.popSub}>Resolved</h3>
            <ul>{resolved.map(row)}</ul>
          </>
        )}
      </div>
      {canComment && (
        <div className={s.popFoot}>
          <DraftCard
            slug={slug}
            version={version}
            anchor={null}
            className={s.flat}
            onPosted={onChanged}
            onCancel={onClose}
          />
        </div>
      )}
    </div>
  );
}
