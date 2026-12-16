import { defineConfig } from "vite";

// Builds the sandboxed PDF viewer as one import-free IIFE (spec 46, R9). The
// console inlines this file's text into the PDF frame's srcdoc.
export default defineConfig({
  build: {
    outDir: "build-pdf",
    emptyOutDir: true,
    target: "es2022",
    lib: {
      entry: "src/pdf/viewer.ts",
      formats: ["iife"],
      name: "ArtifactaPdf",
      fileName: () => "pdf-viewer.js",
    },
    rollupOptions: { output: { inlineDynamicImports: true } },
  },
});
