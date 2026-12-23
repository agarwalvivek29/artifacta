package api

import (
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	artifactav1 "github.com/agarwalvivek29/here.now/packages/schema/generated/go/artifacta/v1"
)

func TestSafeRedirect(t *testing.T) {
	for _, ok := range []string{"/", "/a/x", "/a/x?v=2#top", "/docs/cli", "/?q=https://x.co//y", "/loginish"} {
		if got := safeRedirect(ok); got != ok {
			t.Errorf("safeRedirect(%q) = %q, want it kept", ok, got)
		}
	}
	for _, bad := range []string{
		"", "a/x", "https://evil.co", "javascript:alert(1)", "//evil.co", "///evil.co",
		`/\evil.co`, `\/evil.co`, "/\t/evil.co", "/a\r\nSet-Cookie: x=y", "/%zz",
		"/login", "/login?redirect_url=/a/x", "/callback", "/logout", "/a/../logout", "/%6cogout", "/logout/",
		"/" + strings.Repeat("a", maxRedirectLen),
	} {
		if got := safeRedirect(bad); got != "/" {
			t.Errorf("safeRedirect(%q) = %q, want /", bad, got)
		}
	}
}

func startLogin(t *testing.T, p *OIDCProvider, target string) (state string, cookies []*http.Cookie) {
	t.Helper()
	rr := httptest.NewRecorder()
	p.Login(rr, httptest.NewRequest(http.MethodGet, target, nil))
	return issuedState(t, rr), readCookies(rr)
}

func finishLogin(p *OIDCProvider, state string, cookies []*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/callback?state="+state+"&code=mock-code", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rr := httptest.NewRecorder()
	p.Callback(rr, req)
	return rr
}

func TestOIDCReturnsToTheRequestedPage(t *testing.T) {
	p := newTestProvider(t, newMockIDP(t, "test-client", "s", "e@x.co"))
	for asked, want := range map[string]string{
		"/a/x?v=2#top":    "/a/x?v=2#top",
		"":                "/",
		"//evil.co":       "/",
		"https://evil.co": "/",
	} {
		state, cookies := startLogin(t, p, "/login?redirect_url="+url.QueryEscape(asked))
		rr := finishLogin(p, state, cookies)
		if rr.Code != http.StatusFound || rr.Header().Get("Location") != want {
			t.Errorf("asked %q: got %d → %q, want 302 → %q", asked, rr.Code, rr.Header().Get("Location"), want)
		}
	}
}

func TestOIDCTwoTabsCanSignInAtOnce(t *testing.T) {
	p := newTestProvider(t, newMockIDP(t, "test-client", "s", "e@x.co"))
	s1, c1 := startLogin(t, p, "/login?redirect_url=/a/one")
	s2, c2 := startLogin(t, p, "/login?redirect_url=/a/two")
	if c1[0].Name == c2[0].Name {
		t.Fatalf("both attempts use the cookie %s", c1[0].Name)
	}
	jar := append(c1, c2...)
	for state, want := range map[string]string{s1: "/a/one", s2: "/a/two"} {
		if got := finishLogin(p, state, jar).Header().Get("Location"); got != want {
			t.Errorf("returned to %q, want %q", got, want)
		}
	}
}

func TestOIDCRejectsAnAlteredOrBorrowedFlowCookie(t *testing.T) {
	p := newTestProvider(t, newMockIDP(t, "test-client", "s", "e@x.co"))
	state, cookies := startLogin(t, p, "/login?redirect_url=/a/x")
	flow := cookies[0]

	// The same secret signs sessions: a flow cookie must not pass as one.
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: flow.Value})
	if _, ok := p.Identify(req); ok {
		t.Fatal("a flow cookie was accepted as a session")
	}

	parts := strings.Split(flow.Value, ".")
	parts[2] = b64.EncodeToString([]byte("/a/other"))
	altered := &http.Cookie{Name: flow.Name, Value: strings.Join(parts, ".")}
	if rr := finishLogin(p, state, []*http.Cookie{altered}); rr.Code != http.StatusBadRequest {
		t.Fatalf("altered cookie: got %d, want 400", rr.Code)
	}

	_, other := startLogin(t, p, "/login")
	borrowed := &http.Cookie{Name: flow.Name, Value: other[0].Value}
	if rr := finishLogin(p, state, []*http.Cookie{borrowed}); rr.Code != http.StatusBadRequest {
		t.Fatalf("another attempt's cookie: got %d, want 400", rr.Code)
	}
}

func TestLocalLoginReturnsToTheRequestedPage(t *testing.T) {
	h := newTestServer(t, t.TempDir(), &Local{Token: "tok", ID: &artifactav1.Identity{Sub: "local:me"}}).Routes()

	for _, path := range []string{"/login?redirect_url=/a/x", "/login?redirect_url=/a/x&token=nope"} {
		if body := get(t, h, path).Body.String(); !strings.Contains(body, `name="redirect_url" value="/a/x"`) {
			t.Errorf("%s: the form lost the return path", path)
		}
	}
	if body := get(t, h, "/login?redirect_url="+url.QueryEscape(`/a"><script>`)).Body.String(); strings.Contains(body, "<script>") {
		t.Error("the return path is not escaped in the form")
	}
	for asked, want := range map[string]string{"/a/x": "/a/x", "//evil.co": "/"} {
		rr := get(t, h, "/login?token=tok&redirect_url="+url.QueryEscape(asked))
		if rr.Code != http.StatusFound || rr.Header().Get("Location") != want {
			t.Errorf("asked %q: got %d → %q, want 302 → %q", asked, rr.Code, rr.Header().Get("Location"), want)
		}
	}
}

// A real cookie jar applies the flow cookie's path and expiry as a browser does.
func TestOIDCReturnsToTheRequestedPageWithABrowserCookieJar(t *testing.T) {
	p := newTestProvider(t, newMockIDP(t, "test-client", "s", "dana@x.co"))
	srv := newTestServer(t, t.TempDir(), p)
	srv.OIDC = p
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	visit := func(path string) *http.Response {
		t.Helper()
		resp, err := client.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp
	}

	idp, err := url.Parse(visit("/login?redirect_url=/a/x").Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	callback := "/callback?code=mock-code&state=" + idp.Query().Get("state")
	if got := visit(callback).Header.Get("Location"); got != "/a/x" {
		t.Fatalf("returned to %q, want /a/x", got)
	}
	if got := visit("/me").StatusCode; got != http.StatusOK {
		t.Fatalf("/me after sign-in: got %d", got)
	}
	if got := visit(callback).StatusCode; got != http.StatusBadRequest {
		t.Fatalf("replayed callback: got %d, want 400 (the flow cookie is single use)", got)
	}
}
