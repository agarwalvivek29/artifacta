package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	artifactav1 "github.com/agarwalvivek29/here.now/packages/schema/generated/go/artifacta/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// directive returns the value of one CSP directive ("" when absent).
func directive(csp, name string) string {
	for _, d := range strings.Split(csp, ";") {
		d = strings.TrimSpace(d)
		if d == name || strings.HasPrefix(d, name+" ") {
			return strings.TrimSpace(strings.TrimPrefix(d, name))
		}
	}
	return ""
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "http://here.now"+path, nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestConsolePagesServeIndexForEveryone(t *testing.T) {
	for _, auth := range []fakeAuth{{ok: false}, {id: &artifactav1.Identity{Sub: "local:me"}, ok: true}} {
		h := newTestServer(t, t.TempDir(), auth).Routes()
		for _, p := range []string{"/", "/a/anyslug", "/docs", "/docs/cli"} {
			rr := get(t, h, p)
			if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "<html") {
				t.Fatalf("GET %s (authed=%v): got %d", p, auth.ok, rr.Code)
			}
			if cc := rr.Header().Get("Cache-Control"); cc != "no-cache" {
				t.Errorf("GET %s: Cache-Control %q, want no-cache (R13)", p, cc)
			}
		}
	}
}

func TestConsoleHasNoCatchAll(t *testing.T) {
	h := newTestServer(t, t.TempDir(), fakeAuth{ok: false}).Routes()
	for _, p := range []string{"/favicon.ico", "/folders", "/inbox", "/nope/deeper", "/_static/", "/_static/index.html", "/docs/a/b"} {
		if rr := get(t, h, p); rr.Code != http.StatusNotFound {
			t.Errorf("GET %s: got %d, want 404 (explicit page allowlist, R13)", p, rr.Code)
		}
	}
}

func TestDocsUseTheStrictPagePolicy(t *testing.T) {
	h := newTestServer(t, t.TempDir(), fakeAuth{ok: false}).Routes()
	for _, p := range []string{"/docs", "/docs/sharing"} {
		rr := get(t, h, p)
		if strings.Contains(rr.Body.String(), `content="viewer"`) {
			t.Errorf("GET %s: docs must not be served as the viewer page", p)
		}
		if csp := rr.Header().Get("Content-Security-Policy"); strings.Contains(csp, "'unsafe-inline' http") || !strings.Contains(csp, "script-src http://here.now/_static/;") {
			t.Errorf("GET %s: CSP %q, want the strict console page policy", p, csp)
		}
	}
}

func TestViewerPageIsMarkedDashboardIsNot(t *testing.T) {
	h := newTestServer(t, t.TempDir(), fakeAuth{ok: false}).Routes()
	if !strings.Contains(get(t, h, "/a/x").Body.String(), `content="viewer"`) {
		t.Error("viewer page is missing the viewer marker")
	}
	if strings.Contains(get(t, h, "/").Body.String(), `content="viewer"`) {
		t.Error("dashboard page carries the viewer marker")
	}
}

func TestDashboardCSPIsStrictAndPathRestricted(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), fakeAuth{ok: false})
	srv.LogoURL = "https://cdn.example.com/brand/logo.svg"
	csp := get(t, srv.Routes(), "/").Header().Get("Content-Security-Policy")
	static := "http://here.now/_static/"
	if got := directive(csp, "script-src"); got != static {
		t.Errorf("script-src = %q, want only %q (no 'self', no inline; R1/R2)", got, static)
	}
	for _, d := range []string{"style-src", "font-src"} {
		if v := directive(csp, d); !strings.Contains(v, static) || strings.Contains(v, "'self'") {
			t.Errorf("%s = %q, want the /_static source and no bare 'self'", d, v)
		}
	}
	for d, want := range map[string]string{"base-uri": "'none'", "form-action": "'self'", "frame-ancestors": "'self'", "default-src": "'none'"} {
		if v := directive(csp, d); v != want {
			t.Errorf("%s = %q, want %q", d, v, want)
		}
	}
	if !strings.Contains(directive(csp, "img-src"), "https://cdn.example.com") {
		t.Errorf("img-src %q does not allow the configured logo origin", directive(csp, "img-src"))
	}
}

func TestViewerCSPKeepsArtifactPolicyAndAddsStatic(t *testing.T) {
	for _, egress := range []bool{false, true} {
		srv := newTestServer(t, t.TempDir(), fakeAuth{ok: false})
		srv.Egress = egress
		csp := get(t, srv.Routes(), "/a/x").Header().Get("Content-Security-Policy")
		script := directive(csp, "script-src")
		if !strings.Contains(script, "'unsafe-inline'") || !strings.Contains(script, "http://here.now/_static/") || strings.Contains(script, "'self'") {
			t.Errorf("egress=%v script-src = %q, want inline + /_static only", egress, script)
		}
		if !strings.Contains(directive(csp, "img-src"), "'self'") {
			t.Errorf("egress=%v img-src lacks 'self' for shell-rendered images", egress)
		}
		if directive(csp, "frame-ancestors") != "'self'" || directive(csp, "frame-src") != "'self'" {
			t.Errorf("egress=%v frame directives wrong: %q", egress, csp)
		}
		if egress != strings.Contains(directive(csp, "connect-src"), "https:") {
			t.Errorf("egress=%v connect-src = %q", egress, directive(csp, "connect-src"))
		}
	}
}

func TestStaticWithoutConsoleBuildIs404(t *testing.T) {
	h := newTestServer(t, t.TempDir(), fakeAuth{ok: false}).Routes()
	if rr := get(t, h, "/_static/index-AbCd1234.js"); rr.Code != http.StatusNotFound {
		t.Fatalf("got %d, want 404", rr.Code)
	}
}

func TestHashedAssetDetection(t *testing.T) {
	for name, want := range map[string]bool{
		"index-BXq7a9Zk.js": true, "_commonjsHelpers-Cm3ULXDu.js": true, "inter-latin-wght-normal-Dx4kXJAl.woff2": true,
		"theme-init.js": false, "index.js": false,
	} {
		if got := hashedAsset.MatchString(name); got != want {
			t.Errorf("hashedAsset(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestConsoleConfigIsPublicAndNonSecret(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), fakeAuth{ok: false})
	srv.OrgName, srv.LogoURL, srv.UploadUI, srv.RootDomain = "Aspora", "https://x/logo.png", true, "artifacta.example"
	rr := get(t, srv.Routes(), "/console/config")
	if rr.Code != http.StatusOK {
		t.Fatalf("got %d", rr.Code)
	}
	var got map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"org_name": "Aspora", "logo_url": "https://x/logo.png", "upload_enabled": true, "root_domain": "artifacta.example"}
	if len(got) != len(want) {
		t.Fatalf("config has unexpected fields: %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
}

func TestLibraryGroupsLikeTheDashboardAndProjects(t *testing.T) {
	caller := &artifactav1.Identity{Sub: "local:me", Email: "me@localhost"}
	srv := newTestServer(t, t.TempDir(), fakeAuth{id: caller, ok: true})
	putArtifact(t, srv, "mine1", caller.GetSub(), "Mine", artifactav1.Visibility_VISIBILITY_PRIVATE)
	putArtifact(t, srv, "myorg", caller.GetSub(), "My Org Doc", artifactav1.Visibility_VISIBILITY_ORG)
	putArtifact(t, srv, "shared1", "local:other", "Shared", artifactav1.Visibility_VISIBILITY_INVITED)
	if err := srv.Store.AddGrant(&artifactav1.Grant{Slug: "shared1", GranteeSub: caller.GetSub(), GrantedBy: "local:other", CreatedAt: timestamppb.Now()}); err != nil {
		t.Fatal(err)
	}
	putArtifact(t, srv, "org1", "local:other", "Org", artifactav1.Visibility_VISIBILITY_ORG)
	putArtifact(t, srv, "hidden", "local:other", "Not mine", artifactav1.Visibility_VISIBILITY_PRIVATE)

	rr := get(t, srv.Routes(), "/library")
	if rr.Code != http.StatusOK {
		t.Fatalf("got %d", rr.Code)
	}
	body := rr.Body.String()
	if strings.Contains(body, "owner_sub") || strings.Contains(body, "local:other") || strings.Contains(body, "VISIBILITY_") {
		t.Fatalf("library leaked internal fields: %s", body)
	}
	var lib struct {
		Mine, Shared, Org []struct {
			Slug       string `json:"slug"`
			Visibility string `json:"visibility"`
			IsOwner    bool   `json:"is_owner"`
		}
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &lib); err != nil {
		t.Fatal(err)
	}
	slugs := func(xs []struct {
		Slug       string `json:"slug"`
		Visibility string `json:"visibility"`
		IsOwner    bool   `json:"is_owner"`
	}) string {
		var out []string
		for _, x := range xs {
			out = append(out, x.Slug+":"+x.Visibility+":"+map[bool]string{true: "owner", false: "viewer"}[x.IsOwner])
		}
		return strings.Join(out, ",")
	}
	if got := slugs(lib.Mine); !strings.Contains(got, "mine1:private:owner") || !strings.Contains(got, "myorg:org:owner") {
		t.Errorf("mine = %s", got)
	}
	if got := slugs(lib.Shared); got != "shared1:invited:viewer" {
		t.Errorf("shared = %s", got)
	}
	if got := slugs(lib.Org); got != "org1:org:viewer" {
		t.Errorf("org = %s (the caller's own org artifact must not repeat)", got)
	}
}

func TestLibraryRequiresSignIn(t *testing.T) {
	rr := get(t, newTestServer(t, t.TempDir(), fakeAuth{ok: false}).Routes(), "/library")
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("got %d, want 401", rr.Code)
	}
}

func TestLegacyUIServesTheOldPages(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), fakeAuth{ok: false})
	srv.LegacyUI = true
	h := srv.Routes()
	if body := get(t, h, "/").Body.String(); !strings.Contains(body, `href="/login"`) {
		t.Errorf("legacy root is not the old sign-in page")
	}
	rr := get(t, h, "/a/x")
	if !strings.Contains(rr.Body.String(), `id="frame"`) {
		t.Errorf("legacy /a/{slug} is not the old viewer")
	}
	if csp := rr.Header().Get("Content-Security-Policy"); csp != srv.contentCSP(false, "frame-src 'self'") {
		t.Errorf("legacy viewer CSP changed: %q", csp)
	}
}
