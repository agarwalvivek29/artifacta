/**
 * True when the user came here from another ArtifactA page, so Back can return to
 * it. Arriving through sign-in doesn't count: the referrer is then the sign-in
 * page, or this same page from before the redirect.
 */
export function cameFromConsole(
  referrer: string = document.referrer,
  here: string = window.location.href,
): boolean {
  try {
    const from = new URL(referrer);
    const to = new URL(here);
    return (
      from.origin === to.origin &&
      from.pathname !== to.pathname &&
      !["/login", "/callback"].includes(from.pathname)
    );
  } catch {
    return false; // none, or unparsable
  }
}
