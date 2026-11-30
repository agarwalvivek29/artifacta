package web

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestEmbeddedConsoleAlwaysHasAnIndex(t *testing.T) {
	// Without a console build the placeholder is served; with one, the real
	// index. Either way a Go build never ships an empty "/" (spec 46, R4).
	idx := ConsoleIndex(false)
	if len(idx) == 0 || !strings.Contains(string(idx), "<html") {
		t.Fatalf("console index is empty or not HTML")
	}
	if ConsoleBuilt() == strings.Contains(string(idx), placeholderMarker) {
		t.Fatalf("ConsoleBuilt()=%v disagrees with the served index", ConsoleBuilt())
	}
}

func TestConsoleIndexMarksViewerPages(t *testing.T) {
	if !strings.Contains(string(ConsoleIndex(true)), `name="artifacta-page" content="viewer"`) {
		t.Fatal("viewer page is not marked")
	}
	if strings.Contains(string(ConsoleIndex(false)), "artifacta-page") {
		t.Fatal("dashboard page must not carry the viewer marker")
	}
}

func TestAssetFromServesOnlyKnownFiles(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":                    {Data: []byte("<html>")},
		"index-AbCd1234.js":             {Data: []byte("js")},
		"_commonjsHelpers-Zz99Yy88.js":  {Data: []byte("helpers")},
		"index-AbCd1234.css":            {Data: []byte("css")},
		"inter-latin-wght-normal.woff2": {Data: []byte("font")},
		"notes.txt":                     {Data: []byte("x")},
		"fonts/a.woff2":                 {Data: []byte("nested")},
	}
	cases := []struct {
		name, ct string
		ok       bool
	}{
		{"index-AbCd1234.js", "text/javascript; charset=utf-8", true},
		{"_commonjsHelpers-Zz99Yy88.js", "text/javascript; charset=utf-8", true},
		{"index-AbCd1234.css", "text/css; charset=utf-8", true},
		{"inter-latin-wght-normal.woff2", "font/woff2", true},
		{"fonts/a.woff2", "font/woff2", true},
		{"index.html", "", false}, // the page is served by page routes only
		{"notes.txt", "", false},  // unknown types are never served
		{"fonts/", "", false},     // no directory listing
		{"../web.go", "", false},  // no traversal
		{"missing-AbCd1234.js", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		_, ct, ok := assetFrom(fsys, c.name)
		if ok != c.ok || ct != c.ct {
			t.Errorf("assetFrom(%q) = (%q, %v), want (%q, %v)", c.name, ct, ok, c.ct, c.ok)
		}
	}
	if _, _, ok := assetFrom(nil, "index-AbCd1234.js"); ok {
		t.Error("nil filesystem (no console build) must serve nothing")
	}
}
