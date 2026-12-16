import { forwardRef, useState } from "react";
import { postComment, resolveComment } from "../../api/artifacts";
import { ApiError } from "../../api/client";
import type { WireAnchor, WireComment } from "../../api/wire";
import { Avatar } from "../../components/Avatar";
import { Button } from "../../components/Button";
import { displayName, shortTime, type Thread } from "./comments";
import s from "./Comments.module.css";

type CardProps = {
  slug: string;
  thread: Thread;
  active: boolean;
  isOwner: boolean;
  canComment: boolean;
  style?: React.CSSProperties;
  className?: string;
  onActivate: () => void;
  onChanged: () => void;
};

/**
 * One discussion. Inactive, it is a one-line preview; active, it shows the
 * whole thread with a reply box. All user content renders as React text only.
 */
export const ThreadCard = forwardRef<HTMLElement, CardProps>(
  function ThreadCard(
    {
      slug,
      thread,
      active,
      isOwner,
      canComment,
      style,
      className = "",
      onActivate,
      onChanged,
    },
    ref,
  ) {
    const { root, replies } = thread;
    const last = replies.length ? replies[replies.length - 1] : root;
    if (!active) {
      return (
        <button
          ref={ref as React.Ref<HTMLButtonElement>}
          type="button"
          className={`${s.compact} ${className}`}
          style={style}
          onClick={onActivate}
          aria-label={`Open discussion by ${displayName(root.author_email)}`}
          data-id={root.id}
        >
          <Avatar email={last.author_email || "?"} size={20} />
          <b className={s.name}>{displayName(last.author_email)}</b>
          <span className={s.preview}>{last.body}</span>
          {replies.length > 0 && (
            <span className={s.n}>{replies.length + 1}</span>
          )}
        </button>
      );
    }
    return (
      <article
        ref={ref}
        className={`${s.card} ${s.active} ${className}`}
        style={style}
        data-id={root.id}
        aria-label={`Discussion by ${displayName(root.author_email)}`}
      >
        <Meta c={root} />
        <p className={s.body}>{root.body}</p>
        {replies.length > 0 && (
          <div className={s.replies}>
            {replies.map((r) => (
              <div key={r.id}>
                <Meta c={r} small />
                <p className={s.body}>{r.body}</p>
              </div>
            ))}
          </div>
        )}
        {(canComment || isOwner) && (
          <ReplyRow
            slug={slug}
            root={root}
            canReply={canComment}
            canResolve={isOwner && !root.resolved}
            onChanged={onChanged}
          />
        )}
      </article>
    );
  },
);

function ReplyRow({
  slug,
  root,
  canReply,
  canResolve,
  onChanged,
}: {
  slug: string;
  root: WireComment;
  canReply: boolean;
  canResolve: boolean;
  onChanged: () => void;
}) {
  const [text, setText] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const reply = async () => {
    const v = text.trim();
    if (!v || busy) return;
    setBusy(true);
    setErr("");
    try {
      await postComment(slug, { body: v, parent_id: root.id });
      setText("");
      onChanged();
    } catch (e) {
      setErr(
        e instanceof ApiError && e.status === 404
          ? "You can’t reply here."
          : "Couldn’t post. Try again.",
      );
    } finally {
      setBusy(false);
    }
  };
  const resolve = async () => {
    setBusy(true);
    try {
      await resolveComment(slug, root.id);
      onChanged();
    } catch {
      setErr("Couldn’t resolve. Try again.");
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <form
        className={s.replyRow}
        onSubmit={(e) => {
          e.preventDefault();
          reply();
        }}
      >
        {canReply && (
          <>
            <label className="sr-only" htmlFor={`r-${root.id}`}>
              Reply
            </label>
            <input
              id={`r-${root.id}`}
              maxLength={4000}
              placeholder="Reply"
              value={text}
              onChange={(e) => setText(e.target.value)}
              autoComplete="off"
            />
          </>
        )}
        {canResolve && (
          <Button size="sm" onClick={resolve} disabled={busy}>
            Resolve
          </Button>
        )}
      </form>
      {err && <span className={s.err}>{err}</span>}
    </>
  );
}

/** The composer for a new discussion on selected text or a block. */
export const DraftCard = forwardRef<
  HTMLFormElement,
  {
    slug: string;
    version: number;
    anchor: WireAnchor | null;
    style?: React.CSSProperties;
    className?: string;
    onPosted: () => void;
    onCancel: () => void;
  }
>(function DraftCard(
  { slug, version, anchor, style, className = "", onPosted, onCancel },
  ref,
) {
  const [body, setBody] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const submit = async () => {
    const v = body.trim();
    if (!v) {
      setErr("Comment can’t be empty.");
      return;
    }
    setBusy(true);
    setErr("");
    try {
      await postComment(slug, {
        body: v,
        version,
        ...(anchor ? { anchor } : {}),
      });
      setBody("");
      onPosted();
    } catch (e) {
      setErr(
        e instanceof ApiError && e.status === 404
          ? "You can’t comment here."
          : "Couldn’t post. Try again.",
      );
    } finally {
      setBusy(false);
    }
  };
  return (
    <form
      ref={ref}
      className={`${s.card} ${s.active} ${className}`}
      style={style}
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      <label className="sr-only" htmlFor="draft-comment">
        Comment
      </label>
      <textarea
        id="draft-comment"
        rows={3}
        maxLength={4000}
        autoFocus
        placeholder={anchor ? "Add a comment" : `Comment on v${version}`}
        value={body}
        onChange={(e) => setBody(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
            e.preventDefault();
            submit();
          } else if (e.key === "Escape") onCancel();
        }}
      />
      <div className={s.row}>
        <span className={err ? s.err : s.hint}>
          {err || "⌘ + Enter to post"}
        </span>
        <span className={s.actions}>
          <Button size="sm" variant="ghost" onClick={onCancel}>
            Cancel
          </Button>
          <Button size="sm" variant="primary" type="submit" disabled={busy}>
            Comment
          </Button>
        </span>
      </div>
    </form>
  );
});

export function Meta({ c, small }: { c: WireComment; small?: boolean }) {
  return (
    <div className={s.meta}>
      <Avatar email={c.author_email || "?"} size={small ? 20 : 22} />
      <b className={s.name} title={c.author_email}>
        {displayName(c.author_email)}
      </b>
      <span className={s.time}>{shortTime(c.created_at)}</span>
      {c.resolved && <span className={s.resolvedTag}>resolved</span>}
    </div>
  );
}
