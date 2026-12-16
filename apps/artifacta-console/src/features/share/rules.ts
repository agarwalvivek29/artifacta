// Pure sharing rules, shared by the Share dialog and its tests. Mirrors the
// server's label rules (internal/api label validation) so the UI can explain a
// rejection before the round trip; the server remains the authority.

export const VIS = ["private", "invited", "org", "link"] as const;
export type Visibility = (typeof VIS)[number];

/** Unknown or missing server values fall back to private (fail closed). */
export function normalizeVis(v: unknown): Visibility {
  return typeof v === "string" && (VIS as readonly string[]).includes(v)
    ? (v as Visibility)
    : "private";
}

const LABEL_RE = /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/;
const RESERVED = new Set([
  "www",
  "api",
  "app",
  "admin",
  "login",
  "logout",
  "auth",
  "callback",
  "sso",
  "health",
  "metrics",
  "status",
  "dashboard",
  "static",
  "assets",
  "cdn",
  "docs",
  "help",
  "mail",
  "artifacta",
]);
const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export type LabelState = {
  state: "idle" | "claimed" | "bad" | "ok";
  msg: string;
};

export function checkLabel(raw: string, current: string): LabelState {
  const v = raw.trim().toLowerCase();
  if (v === "")
    return { state: "idle", msg: "Optional: a memorable name for the URL." };
  if (v === current)
    return { state: "claimed", msg: "This name is claimed for this artifact." };
  if (!LABEL_RE.test(v))
    return {
      state: "bad",
      msg: "Only lower-case letters, numbers and hyphens; no leading or trailing hyphen.",
    };
  if (RESERVED.has(v)) return { state: "bad", msg: `“${v}” is reserved.` };
  return { state: "ok", msg: "Available to claim." };
}

export const validEmail = (e: string) => EMAIL_RE.test(e.trim());

// Google-style sharing: General access plus the people with access. Each
// change in the dialog applies at once.

/** What the "General access" menu offers. Restricted = private or invited. */
export type GeneralAccess = "restricted" | "org" | "link";

export function generalFrom(v: Visibility): GeneralAccess {
  return v === "org" || v === "link" ? v : "restricted";
}

/** Restricted means invited when anyone besides the owner has access, else private. */
export function visibilityFor(
  g: GeneralAccess,
  peopleCount: number,
): Visibility {
  if (g === "restricted") return peopleCount > 0 ? "invited" : "private";
  return g;
}

export type SharePerson = { id: string; email: string };

/** Splits pasted or typed text into emails ("a@x.com, b@y.com"). */
export function splitEmails(raw: string): string[] {
  return raw
    .split(/[\s,;]+/)
    .map((e) => e.trim().toLowerCase())
    .filter(Boolean);
}
