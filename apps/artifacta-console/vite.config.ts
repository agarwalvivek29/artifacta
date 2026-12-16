import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";
import { docsPlugin } from "./vite.docs";

// The console is embedded in the Go binary (ADR-0030). Every built asset is
// served from /_static/ with immutable caching; index.html is served by Go for
// each page route (/, /a/{slug}, ...). In dev, Vite proxies API calls to a
// local `artifacta serve`.
const api = process.env.ARTIFACTA_DEV_API ?? "http://localhost:8080";
const proxied = [
  "/artifacts",
  "/library",
  "/console",
  "/me",
  "/version",
  "/login",
  "/callback",
  "/logout",
  "/audit",
];

export default defineConfig({
  base: "/_static/",
  plugins: [react(), docsPlugin()],
  build: {
    outDir: "dist",
    assetsDir: "",
    // Never inline assets as data: URLs: the console CSP only allows fonts and
    // styles from /_static/ (spec 46, R1).
    assetsInlineLimit: 0,
    sourcemap: false,
    chunkSizeWarningLimit: 900,
  },
  server: {
    proxy: Object.fromEntries([
      ...proxied.map((p) => [p, api]),
      ["^/a/[^/]+/(raw|v/\\d+/raw)", api],
    ]),
  },
  test: {
    environment: "jsdom",
    globals: true,
    setupFiles: ["src/test/setup.ts"],
    css: false,
    // Node >= 25 ships its own (file-less, unusable) localStorage global that
    // shadows jsdom's; turn it off so tests see the browser implementation.
    pool: "forks",
    poolOptions: {
      forks: {
        execArgv:
          Number(process.versions.node.split(".")[0]) >= 25
            ? ["--no-experimental-webstorage"]
            : [],
      },
    },
  },
});
