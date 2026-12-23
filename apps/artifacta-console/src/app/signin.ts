import { useEffect, useRef, useState } from "react";

/** The sign-in link that brings the user back to the page they are on. */
export function loginURL(loc: Location = window.location): string {
  const here = loc.pathname + loc.search + loc.hash;
  return `/login?redirect_url=${encodeURIComponent(here)}`;
}

/** Leaves for `url` without keeping this page in history, so Back from the
 * sign-in page doesn't bounce straight into signing in again. */
export const browser = {
  leaveTo: (url: string) => window.location.replace(url),
};

const TRIED_KEY = "artifacta:signin-tried";
const TRIED_FOR_MS = 2 * 60_000;
const SIGNED_OUT_KEY = "artifacta:signed-out";

/** Remembers that the user chose to sign out in this tab, so that going Back to
 * an artifact asks before signing them in again (their SSO session may live on). */
export function rememberSignOut() {
  try {
    sessionStorage.setItem(SIGNED_OUT_KEY, "1");
  } catch {
    /* storage blocked: the viewer then asks anyway */
  }
}

function choseSignOut(): boolean {
  try {
    return sessionStorage.getItem(SIGNED_OUT_KEY) !== null;
  } catch {
    return false;
  }
}

function triedRecently(path: string): boolean {
  try {
    const t = JSON.parse(sessionStorage.getItem(TRIED_KEY) ?? "null");
    return t?.path === path && Date.now() - t.at < TRIED_FOR_MS;
  } catch {
    return false;
  }
}

/**
 * Sends a signed-out user to sign in when `needed`, unless they should be asked
 * first. Returns why: "signed-out" if they just signed out, or "retry" if this
 * was already tried for this page and they came back still signed out (say,
 * cookies are blocked), which would otherwise redirect forever.
 */
export function useSigninRedirect(needed: boolean, signedIn: boolean) {
  const [ask, setAsk] = useState<"signed-out" | "retry" | null>(null);
  const leaving = useRef(false);
  useEffect(() => {
    if (signedIn) {
      try {
        sessionStorage.removeItem(TRIED_KEY);
        sessionStorage.removeItem(SIGNED_OUT_KEY);
      } catch {
        /* storage blocked: nothing was recorded */
      }
      return;
    }
    if (!needed || leaving.current) return;
    if (choseSignOut()) {
      setAsk("signed-out");
      return;
    }
    const path = window.location.pathname;
    if (triedRecently(path)) {
      setAsk("retry");
      return;
    }
    try {
      sessionStorage.setItem(
        TRIED_KEY,
        JSON.stringify({ path, at: Date.now() }),
      );
    } catch {
      // Without a record we couldn't stop a loop, so ask instead.
      setAsk("retry");
      return;
    }
    leaving.current = true;
    browser.leaveTo(loginURL());
  }, [needed, signedIn]);
  return ask;
}
