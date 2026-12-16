package web

import (
	"bytes"
	"embed"
	"io/fs"
	"path"
	"strings"
)

// The React console (ADR-0030) is built by scripts/build-console.sh into
// internal/web/console/dist/ and embedded here. "all:" keeps files whose names
// start with "_" or "." (Rollup chunk names such as _commonjsHelpers-*.js), which
// a plain directory pattern would silently drop (spec 46, R4). The tracked
// placeholder.html keeps every Go build compiling when the console was not built;
// release builds refuse to ship it (R5).
//
//go:embed all:console
var consoleFS embed.FS

const placeholderMarker = "<!-- artifacta-console-placeholder -->"

var (
	consoleIndex []byte
	consoleDist  fs.FS
	consoleBuilt bool
)

func init() {
	if b, err := consoleFS.ReadFile("console/dist/index.html"); err == nil && !bytes.Contains(b, []byte(placeholderMarker)) {
		consoleIndex = b
		consoleBuilt = true
		consoleDist, _ = fs.Sub(consoleFS, "console/dist")
		return
	}
	consoleIndex, _ = consoleFS.ReadFile("console/placeholder.html")
}

// ConsoleBuilt reports whether a real console build is embedded (false means the
// dev placeholder is served).
func ConsoleBuilt() bool { return consoleBuilt }

// ConsoleIndex returns the console's index.html (or the placeholder). When
// viewer is true the page is marked so the console knows it was loaded with the
// viewer's CSP (an artifact must never render under the dashboard policy).
func ConsoleIndex(viewer bool) []byte {
	if !viewer {
		return consoleIndex
	}
	return bytes.Replace(consoleIndex, []byte("<head>"), []byte(`<head><meta name="artifacta-page" content="viewer">`), 1)
}

// staticMIME is an explicit table: the distroless image has no /etc/mime.types,
// and every served type must be exact because responses carry nosniff (R13).
var staticMIME = map[string]string{
	".js":    "text/javascript; charset=utf-8",
	".mjs":   "text/javascript; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".woff2": "font/woff2",
	".woff":  "font/woff",
	".svg":   "image/svg+xml",
	".png":   "image/png",
	".json":  "application/json",
	".wasm":  "application/wasm",
}

// ConsoleAsset returns an embedded console asset by its /_static/ name. ok is
// false for anything that is not a plain, known-type file in the build output
// (directories, index.html, traversal, unknown extensions), so /_static never
// lists directories or serves unexpected types.
func ConsoleAsset(name string) (body []byte, contentType string, ok bool) {
	return assetFrom(consoleDist, name)
}

func assetFrom(fsys fs.FS, name string) ([]byte, string, bool) {
	if fsys == nil || name == "" || strings.Contains(name, "..") || strings.HasSuffix(name, "/") || name == "index.html" {
		return nil, "", false
	}
	ct, known := staticMIME[strings.ToLower(path.Ext(name))]
	if !known {
		return nil, "", false
	}
	b, err := fs.ReadFile(fsys, path.Clean(name))
	if err != nil {
		return nil, "", false
	}
	return b, ct, true
}
