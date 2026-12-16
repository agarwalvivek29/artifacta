// pdf.js ships no types for its worker module; we only hand it to pdf.js as the
// main-thread ("fake") worker implementation.
declare module "pdfjs-dist/build/pdf.worker.mjs" {
  export const WorkerMessageHandler: unknown;
}
