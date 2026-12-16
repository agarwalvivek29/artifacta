import { useEffect, useRef, useState } from "react";
import { rawURL } from "../../api/artifacts";
import { frameDocument } from "../../bridge/inject";
import { frameHTML } from "./render";

export type FrameState =
  | { status: "loading" }
  | { status: "denied" }
  | { status: "error" }
  | { status: "ready"; srcdoc: string };

/**
 * Fetches one version's bytes exactly once per explicit open (spec 46, R14):
 * every /raw read writes a VIEW audit row, so this sits outside the query cache
 * (no retries, no focus refetch) and survives React StrictMode's double effect.
 */
export function useArtifactFrame(
  slug: string,
  version: number | null,
  enabled: boolean,
) {
  const [state, setState] = useState<FrameState>({ status: "loading" });
  const requested = useRef<string | null>(null);

  useEffect(() => {
    if (!enabled || version == null) return;
    const key = `${slug}@${version}`;
    if (requested.current === key) return; // StrictMode re-run: already in flight
    requested.current = key;
    setState({ status: "loading" });
    fetch(rawURL(slug, version), { credentials: "same-origin" })
      .then(async (res) => {
        if (requested.current !== key) return; // a newer version was opened
        if (!res.ok) {
          setState({ status: res.status === 404 ? "denied" : "error" });
          return;
        }
        setState({
          status: "ready",
          srcdoc: frameDocument(
            frameHTML(await res.text(), res.headers.get("Content-Type")),
          ),
        });
      })
      .catch(() => {
        if (requested.current === key) setState({ status: "error" });
      });
  }, [slug, version, enabled]);

  return state;
}
