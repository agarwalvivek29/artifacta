import { useLayoutEffect, useRef, useState } from "react";
import type { WireAnchor } from "../../api/wire";
import type { LayoutItem } from "../../bridge/inject";
import { stackCards, type Thread } from "./comments";
import { DraftCard, ThreadCard } from "./ThreadCard";
import s from "./Comments.module.css";

export type Draft = { anchor: WireAnchor; top: number; bottom: number };

type Props = {
  slug: string;
  version: number;
  threads: Thread[];
  layout: Map<string, LayoutItem>;
  activeId: string | null;
  draft: Draft | null;
  isOwner: boolean;
  canComment: boolean;
  onActivate: (id: string | null) => void;
  onChanged: () => void;
  onDraftDone: (posted: boolean) => void;
};

const DRAFT = "__draft__";

// Focusing an off-screen card or bubble would scroll its column and break the
// alignment with the text; the column follows the frame, never itself.
const pinScroll = (e: React.UIEvent<HTMLElement>) => {
  e.currentTarget.scrollTop = 0;
};

/**
 * Wide screens: each discussion sits in the right margin at the height of the
 * text it is about (Notion model). Cards stack in document order when they
 * would collide; only the active one is expanded.
 */
export function MarginComments(p: Props) {
  const refs = useRef(new Map<string, HTMLElement>());
  const box = useRef<HTMLElement>(null);
  const [heights, setHeights] = useState<Map<string, number>>(new Map());
  const [boxH, setBoxH] = useState(0);

  // Measure every card after each render (heights change as threads expand or
  // replies arrive). State only updates when a height differs, so this settles.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useLayoutEffect(() => {
    let changed = false;
    const next = new Map<string, number>();
    refs.current.forEach((el, id) => {
      const h = el.offsetHeight;
      next.set(id, h);
      if (heights.get(id) !== h) changed = true;
    });
    if (changed || next.size !== heights.size) setHeights(next);
    const bh = box.current?.clientHeight ?? 0;
    if (bh !== boxH) setBoxH(bh);
  });

  const items = p.threads
    .filter((t) => p.layout.has(t.root.id))
    .map((t) => ({
      id: t.root.id,
      top: p.layout.get(t.root.id)!.top,
      h: heights.get(t.root.id) ?? (t.root.id === p.activeId ? 160 : 40),
    }));
  if (p.draft)
    items.push({ id: DRAFT, top: p.draft.top, h: heights.get(DRAFT) ?? 140 });
  // The open card must stay readable: if its text sits low on the screen, lift
  // it so its bottom stays inside the margin.
  const pinned = p.draft ? DRAFT : p.activeId;
  const pin = items.find((it) => it.id === pinned);
  if (pin && boxH > 0)
    pin.top = Math.max(8, Math.min(pin.top, boxH - pin.h - 12));
  const pos = stackCards(items, pinned);

  const bind = (id: string) => (el: HTMLElement | null) => {
    if (el) refs.current.set(id, el);
    else refs.current.delete(id);
  };

  return (
    <aside
      ref={box}
      className={s.margin}
      aria-label="Comments beside the page"
      onScroll={pinScroll}
    >
      {p.threads.map((t) => {
        const top = pos.get(t.root.id);
        if (top == null) return null;
        return (
          <ThreadCard
            key={t.root.id}
            ref={bind(t.root.id)}
            className={s.placed}
            style={{ transform: `translateY(${Math.round(top)}px)` }}
            slug={p.slug}
            thread={t}
            active={!p.draft && t.root.id === p.activeId}
            isOwner={p.isOwner}
            canComment={p.canComment}
            onActivate={() => p.onActivate(t.root.id)}
            onChanged={p.onChanged}
          />
        );
      })}
      {p.draft && (
        <DraftCard
          ref={bind(DRAFT)}
          className={s.placed}
          style={{
            transform: `translateY(${Math.round(pos.get(DRAFT) ?? p.draft.top)}px)`,
          }}
          slug={p.slug}
          version={p.version}
          anchor={p.draft.anchor}
          onPosted={() => p.onDraftDone(true)}
          onCancel={() => p.onDraftDone(false)}
        />
      )}
    </aside>
  );
}

/**
 * Narrow screens: a count bubble in a thin strip beside each commented line; the
 * active discussion opens just under its text, over the page.
 */
export function InlineComments(p: Props) {
  const active = p.threads.find(
    (t) => t.root.id === p.activeId && p.layout.has(t.root.id),
  );
  return (
    <>
      <aside
        className={s.strip}
        aria-label="Comments beside the page"
        onScroll={pinScroll}
      >
        {p.threads.map((t) => {
          const l = p.layout.get(t.root.id);
          if (!l) return null;
          const on = t.root.id === p.activeId && !p.draft;
          return (
            <button
              key={t.root.id}
              type="button"
              className={`${s.bubble} ${on ? s.bubbleOn : ""}`}
              style={{ top: Math.round(l.top) }}
              aria-expanded={on}
              aria-label={
                on
                  ? "Hide discussion"
                  : `Open discussion, ${t.replies.length + 1} comments`
              }
              onClick={() => p.onActivate(on ? null : t.root.id)}
            >
              {t.replies.length + 1}
            </button>
          );
        })}
      </aside>
      {active && !p.draft && (
        <ThreadCard
          className={s.under}
          style={{ top: Math.round(p.layout.get(active.root.id)!.bottom + 6) }}
          slug={p.slug}
          thread={active}
          active
          isOwner={p.isOwner}
          canComment={p.canComment}
          onActivate={() => undefined}
          onChanged={p.onChanged}
        />
      )}
      {p.draft && (
        <DraftCard
          className={s.under}
          style={{ top: Math.round(p.draft.bottom + 6) }}
          slug={p.slug}
          version={p.version}
          anchor={p.draft.anchor}
          onPosted={() => p.onDraftDone(true)}
          onCancel={() => p.onDraftDone(false)}
        />
      )}
    </>
  );
}
