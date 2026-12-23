package api

import (
	"net/http"
	"net/url"
	"path"
	"strings"
)

// redirectParam is the /login query parameter naming the page to return to once
// signed in. It is a path on this server, and unrelated to the OAuth redirect_uri.
const redirectParam = "redirect_url"

// maxRedirectLen keeps the sign-in cookie that carries the path well under the
// browsers' 4 KiB cookie limit.
const maxRedirectLen = 1024

// safeRedirect returns raw if it is a path on this server that is safe to send a
// freshly signed-in browser to, else "/". It is what stops /login from being an
// open redirect, so it rejects anything a browser could read as another host:
// absolute URLs, "//host", and backslashes (which browsers treat as slashes).
// The sign-in routes themselves are rejected because returning to them loops or
// signs the user straight back out.
func safeRedirect(raw string) string {
	const home = "/"
	if len(raw) > maxRedirectLen || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") {
		return home
	}
	// Browsers strip tabs and newlines from URLs, so "/\t/host" means "//host".
	if strings.ContainsFunc(raw, func(c rune) bool { return c == '\\' || c < 0x20 || c == 0x7f }) {
		return home
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return home
	}
	switch path.Clean(u.Path) {
	case "/login", "/callback", "/logout":
		return home
	}
	return raw
}

// requestedRedirect is the validated page to return to after r's sign-in.
func requestedRedirect(r *http.Request) string {
	return safeRedirect(r.URL.Query().Get(redirectParam))
}
