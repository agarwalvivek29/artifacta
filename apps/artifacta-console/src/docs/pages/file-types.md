---
title: File types
section: Using ArtifactA
order: 4
summary: Which files you can publish, how each one is displayed, and the sandbox rules artifacts run under.
---

## What you can publish

| You publish                   | Extension                                       | Shown as                                 |
| ----------------------------- | ----------------------------------------------- | ---------------------------------------- |
| HTML page                     | `.html`, `.htm`                                 | The page, in the sandboxed frame         |
| React or other JavaScript app | `.html` with an inline `<script type="module">` | The running app, in the sandboxed frame  |
| Markdown                      | `.md`, `.markdown`                              | A formatted page, in the sandboxed frame |
| Mermaid diagram               | inside a Markdown file                          | A rendered diagram                       |
| SVG                           | `.svg`                                          | The image                                |
| Image                         | `.png`, `.jpg`, `.jpeg`, `.gif`, `.webp`        | The image, shown directly                |
| PDF                           | `.pdf`                                          | The document, page by page               |
| CSV                           | `.csv`                                          | A table                                  |
| Other text                    | `.txt`, `.json`, `.xml` and similar             | Plain text                               |

The CLI decides the type from the file extension. A file with an extension it does not recognize is published as HTML, so give your files the right extension.

Browser upload accepts a smaller set: HTML, PDF, PNG, JPEG, GIF, WebP and SVG.

Every artifact is a single file of up to 25 MiB.

## HTML

An HTML file is stored and shown as it is. Put your CSS in a `<style>` tag and your scripts in `<script>` tags in the same file. Images can be inlined as `data:` URLs.

## React and JavaScript modules

AI assistants often produce a page whose code lives in one `<script type="module">`, written in JSX or TypeScript, that imports React. ArtifactA prepares these when you publish:

- The module is compiled (JSX and TypeScript are supported) and bundled into a plain script inside the same file.
- `react`, `react-dom`, `react-dom/client` and `react/jsx-runtime` are available to import without any setup. They are bundled from a copy kept on the server (React 18.3.1).
- An `importmap` script is removed, since the imports are now bundled.

```html
<!doctype html>
<html>
  <body>
    <div id="root"></div>
    <script type="module">
      import { createRoot } from "react-dom/client";
      function App() {
        return <h1>Hello from React</h1>;
      }
      createRoot(document.getElementById("root")).render(<App />);
    </script>
  </body>
</html>
```

Only the **first** `<script type="module">` in a page is bundled.

If the module imports a package other than the React ones above, what happens depends on the deployment's network setting (see [Network access](/docs/file-types#network-access)):

- **Offline deployments** (the default) cannot fetch it, so the page is stored unchanged and the module will not run. Keep modules dependency-free apart from React, or inline what you need.
- **Deployments that allow network access** keep your imports and import map, and the browser loads the packages from the web when someone opens the page.

Publishing never fails because of this. At worst the page is stored as you wrote it.

A bare `.jsx` or `.tsx` file is not recognized. Wrap the code in an HTML file as shown above.

## Markdown and Mermaid

Markdown is turned into a styled HTML page when you publish, with GitHub-style extras: tables, strikethrough, task lists and automatic links. The page follows the reader's light or dark setting.

Fenced code blocks marked `mermaid` become diagrams:

````text
```mermaid
flowchart LR
  A[Draft] --> B[Review] --> C[Publish]
```
````

Mermaid is bundled into the page, so diagrams render on offline deployments too.

Raw HTML inside a Markdown file is left out. If you need HTML, publish an `.html` file.

## PDFs, images and CSV

- **Images** are shown directly, scaled to fit.
- **PDFs** are drawn page by page in the viewer. No browser PDF plugin is needed.
- **CSV** files are shown as a table.

Comments on PDFs and images apply to the whole file. See [Comments](/docs/comments#pdfs-and-images).

## The sandbox

HTML, React, Markdown and Mermaid artifacts run in a sandboxed frame. This protects you from whatever code an artifact contains:

- Scripts run, but in an isolated origin. They cannot read your session, your cookies or anything else in the console.
- Browser storage (`localStorage`, `sessionStorage`, IndexedDB, cookies) is not available. Accessing it throws an error, so artifacts must keep their state in memory.
- Links within the page scroll to their target. Links to other websites open in a new tab. Relative links to other files do nothing.
- `eval` and other code built at runtime are blocked.
- There is no connection between the artifact and the console. An artifact cannot call ArtifactA on your behalf.

## Network access

Your administrator chooses one of two settings for the whole deployment:

| Setting               | Artifacts can load                                                                                           | Good for                                                               |
| --------------------- | ------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------- |
| **Offline** (default) | Nothing from other sites. Fonts, scripts, styles and images must be inside the file (`data:` URLs are fine). | Sensitive data; nothing leaves your network when someone views a page. |
| **Network allowed**   | Fonts, scripts, styles, images and data from any `https://` address.                                         | Pages that use web fonts or packages from a CDN.                       |

If an artifact looks unstyled or blank, it is probably trying to load something the deployment blocks. See [Troubleshooting](/docs/troubleshooting#an-artifact-is-blank-or-unstyled).

On offline deployments, a page that loads Tailwind from `cdn.tailwindcss.com` gets a bundled copy of Tailwind instead, so Tailwind classes still work. Hand-written CSS is still the most reliable choice.

## Making artifacts that work everywhere

- Keep everything in one file.
- Give fonts a fallback stack, so the page reads well if a web font is blocked.
- Set your own background and text colors, and support both light and dark with `prefers-color-scheme`.
- Do not depend on storage, and wrap any storage access in `try`/`catch`.
- Never add analytics, trackers or other calls home.

AI assistants can follow these rules automatically with the `artifacta-design` skill. See [Use with AI assistants](/docs/agents).
