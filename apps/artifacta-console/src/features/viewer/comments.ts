import type { WireComment } from "../../api/wire";

export type Thread = { root: WireComment; replies: WireComment[] };

export function shortTime(iso?: string) {
  if (!iso) return "";
  const d = new Date(iso);
  return Number.isNaN(d.getTime())
    ? ""
    : d.toLocaleString(undefined, {
        month: "short",
        day: "numeric",
        hour: "numeric",
        minute: "2-digit",
      });
}

/** The part of an email before the @, which is how people read each other's names. */
export function displayName(email?: string) {
  const v = (email || "").trim();
  if (!v) return "someone";
  const at = v.indexOf("@");
  const name = at > 0 ? v.slice(0, at) : v;
  return name.charAt(0).toUpperCase() + name.slice(1);
}

/** Groups a flat comment list into root threads with replies oldest-first. */
export function toThreads(comments: WireComment[]): Thread[] {
  const replies = new Map<string, WireComment[]>();
  const roots: WireComment[] = [];
  for (const c of comments) {
    if (c.parent_id)
      replies.set(c.parent_id, [...(replies.get(c.parent_id) ?? []), c]);
    else roots.push(c);
  }
  return roots.map((root) => ({
    root,
    replies: (replies.get(root.id) ?? [])
      .slice()
      .sort(
        (a, b) =>
          Date.parse(a.created_at ?? "") - Date.parse(b.created_at ?? ""),
      ),
  }));
}

export type StackItem = { id: string; top: number; h: number };

/**
 * Places margin cards beside their anchors without overlapping: each card wants
 * the height of its anchor, cards keep document order, and a colliding card
 * moves down. The active card is pinned to its anchor exactly; cards above it
 * move up to make room, cards below it move down.
 */
export function stackCards(
  items: StackItem[],
  activeId: string | null,
  gap = 8,
): Map<string, number> {
  const sorted = items
    .slice()
    .sort((a, b) => a.top - b.top || a.id.localeCompare(b.id));
  const pos: number[] = [];
  for (let i = 0; i < sorted.length; i++) {
    pos[i] =
      i === 0
        ? sorted[i].top
        : Math.max(sorted[i].top, pos[i - 1] + sorted[i - 1].h + gap);
  }
  const ai =
    activeId == null ? -1 : sorted.findIndex((it) => it.id === activeId);
  if (ai >= 0) {
    pos[ai] = sorted[ai].top;
    for (let i = ai - 1; i >= 0; i--)
      pos[i] = Math.min(pos[i], pos[i + 1] - sorted[i].h - gap);
    for (let i = ai + 1; i < sorted.length; i++)
      pos[i] = Math.max(sorted[i].top, pos[i - 1] + sorted[i - 1].h + gap);
  }
  return new Map(sorted.map((it, i) => [it.id, pos[i]]));
}
