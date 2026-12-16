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

export const VIS_COPY: Record<Visibility, { label: string; desc: string }> = {
  private: {
    label: "Private",
    desc: "Only you can open it. This is the default for every new artifact.",
  },
  invited: {
    label: "Invited",
    desc: "You plus the people you invite by email. Everyone signs in first.",
  },
  org: {
    label: "Org",
    desc: "Anyone in your organization who is signed in can open it. Listed on everyone's dashboard.",
  },
  link: {
    label: "Link",
    desc: "Unlisted: anyone on the VPN with the link can open it, no login needed. Not shown on anyone else's dashboard or in search.",
  },
};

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
