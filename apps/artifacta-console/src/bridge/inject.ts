import bridgeSource from "./bridge.js?raw";

const META_REFRESH = /<meta\b[^>]*?http-equiv\s*=\s*["']?\s*refresh\b[^>]*>/gi;

/**
 * Builds the srcdoc for an HTML artifact: strips <meta http-equiv=refresh>
 * (it would navigate the frame during parse, before the bridge can stop it)
 * and appends the bridge script.
 */
export function frameDocument(html: string): string {
  // The closing tag is split so it can never terminate an enclosing script.
  return (
    html.replace(META_REFRESH, "") +
    "\n<script>" +
    bridgeSource +
    "</scr" +
    "ipt>"
  );
}

export type BridgeMessage =
  | { type: "hn-ready" }
  | { type: "hn-selection-cleared" }
  | { type: "hn-focus"; id: string }
  | { type: "hn-hover-cleared" }
  | { type: "hn-hover"; top: number; bottom: number; left: number }
  | { type: "hn-layout"; items: LayoutItem[]; vh: number }
  | {
      type: "hn-selection";
      quote: string;
      prefix: string;
      suffix: string;
      start: number;
      end: number;
      block: boolean;
      rect: { left: number; top: number; bottom: number };
    };

/** Where one comment anchor sits in the frame's viewport, in CSS px. */
export type LayoutItem = { id: string; top: number; bottom: number };

const MAX_LAYOUT = 500;
const num = (v: unknown) => (Number.isFinite(Number(v)) ? Number(v) : 0);

const MAX_QUOTE = 2000;

/**
 * Validates a message from the frame. The frame is untrusted: anything that is
 * not from our frame window, not tagged, of an unknown type, or oversized is
 * dropped. Values are coerced to the expected primitive types.
 */
export function parseBridgeMessage(
  e: MessageEvent,
  frame: Window | null,
): BridgeMessage | null {
  if (!frame || e.source !== frame) return null;
  const d = e.data as Record<string, unknown> | null;
  if (!d || typeof d !== "object" || d.source !== "artifacta") return null;
  switch (d.type) {
    case "hn-ready":
    case "hn-selection-cleared":
    case "hn-hover-cleared":
      return { type: d.type };
    case "hn-hover":
      return {
        type: "hn-hover",
        top: num(d.top),
        bottom: num(d.bottom),
        left: num(d.left),
      };
    case "hn-layout": {
      if (!Array.isArray(d.items) || d.items.length > MAX_LAYOUT) return null;
      const items: LayoutItem[] = [];
      for (const it of d.items as Record<string, unknown>[]) {
        if (!it || typeof it !== "object" || it.id == null) continue;
        items.push({
          id: String(it.id).slice(0, 200),
          top: num(it.top),
          bottom: num(it.bottom),
        });
      }
      return { type: "hn-layout", items, vh: num(d.vh) };
    }
    case "hn-focus":
      return d.id == null
        ? null
        : { type: "hn-focus", id: String(d.id).slice(0, 200) };
    case "hn-selection": {
      const quote = String(d.quote ?? "");
      if (!quote.trim() || quote.length > MAX_QUOTE) return null;
      const rect = (d.rect ?? {}) as Record<string, unknown>;
      return {
        type: "hn-selection",
        quote,
        prefix: String(d.prefix ?? "").slice(0, 64),
        suffix: String(d.suffix ?? "").slice(0, 64),
        start: Number(d.start) | 0,
        end: Number(d.end) | 0,
        block: d.block === true,
        rect: {
          left: num(rect.left),
          top: num(rect.top),
          bottom: num(rect.bottom),
        },
      };
    }
    default:
      return null;
  }
}
