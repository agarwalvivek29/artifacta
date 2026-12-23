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

function triedRecently(path: string): boolean {
  try {
    const t = JSON.parse(sessionStorage.getItem(TRIED_KEY) ?? "null");
    return t?.path === path && Date.now() - t.at < TRIED_FOR_MS;
  } catch {
    return false;
  }
}

/**
 * Sends a signed-out user to sign in when `needed`. Returns true when that was
 * already tried for this page and they came back still signed out (say, cookies
 * are blocked): the caller then asks, instead of redirecting forever.
 */
export function useSigninRedirect(needed: boolean, signedIn: boolean) {
  const [stuck, setStuck] = useState(false);
  const leaving = useRef(false);
  useEffect(() => {
    if (signedIn) {
      try {
        sessionStorage.removeItem(TRIED_KEY);
      } catch {
        /* storage blocked: nothing was recorded */
      }
      return;
    }
    if (!needed || leaving.current) return;
    const path = window.location.pathname;
    if (triedRecently(path)) {
      setStuck(true);
      return;
    }
    try {
      sessionStorage.setItem(
        TRIED_KEY,
        JSON.stringify({ path, at: Date.now() }),
      );
    } catch {
      // Without a record we couldn't stop a loop, so ask instead.
      setStuck(true);
      return;
    }
    leaving.current = true;
    browser.leaveTo(loginURL());
  }, [needed, signedIn]);
  return stuck;
}
