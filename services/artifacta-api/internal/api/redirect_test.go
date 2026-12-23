package api

import (
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	artifactav1 "github.com/agarwalvivek29/here.now/packages/schema/generated/go/artifacta/v1"
)

func TestSafeRedirect(t *testing.T) {
	for _, ok := range []string{"/", "/a/x", "/a/x?v=2#top", "/docs/cli", "/?q=https://x.co//y", "/loginish"} {
		if got := safeRedirect(ok); got != ok {
			t.Errorf("safeRedirect(%q) = %q, want it kept", ok, got)
		}
	}
	for _, bad := range []string{
		"", "a/x", "/a b", "/é", "https://evil.co", "javascript:alert(1)", "//evil.co", "///evil.co",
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
		"/x#/../logout":   "/x#/../logout", // the fragment must not rewrite the path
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

func TestOIDCManyTabsShareOneCookie(t *testing.T) {
	p := newTestProvider(t, newMockIDP(t, "test-client", "s", "e@x.co"))
	first, jar := startLogin(t, p, "/login?redirect_url=/a/one")
	if len(jar) != 1 {
		t.Fatalf("login set %d cookies, want 1", len(jar))
	}
	req := httptest.NewRequest(http.MethodGet, "/login?redirect_url=/a/two", nil)
	req.AddCookie(jar[0])
	rr := httptest.NewRecorder()
	p.Login(rr, req)
	second := issuedState(t, rr)
	if c := readCookies(rr); len(c) != 1 || c[0].Value != jar[0].Value {
		t.Fatalf("the second tab replaced the first tab's cookie: %v", c)
	}
	for state, want := range map[string]string{first: "/a/one", second: "/a/two"} {
		if got := finishLogin(p, state, jar).Header().Get("Location"); got != want {
			t.Errorf("returned to %q, want %q", got, want)
		}
	}
}

// Two tabs that start before either has the cookie, a blocked cookie and a slow
// sign-in all come back with a state this browser can't prove. They start over
// once and keep the page; a second failure stops and says so.
func TestOIDCStartsOverOnceWhenTheAttemptIsStale(t *testing.T) {
	p := newTestProvider(t, newMockIDP(t, "test-client", "s", "e@x.co"))
	state, own := startLogin(t, p, "/login?redirect_url=/a/x")
	_, other := startLogin(t, p, "/login")
	flow, _ := parseState(state)
	flow.expires = time.Now().Add(-time.Second).Unix()
	expired := p.newState(own[0].Value, flow)

	for name, tc := range map[string]struct {
		state   string
		cookies []*http.Cookie
	}{
		"another tab's cookie": {state, other},
		"no cookie":            {state, nil},
		"expired":              {expired, own},
	} {
		rr := finishLogin(p, tc.state, tc.cookies)
		if got := rr.Header().Get("Location"); rr.Code != http.StatusFound || got != "/login?redirect_url=%2Fa%2Fx&retry=1" {
			t.Fatalf("%s: got %d → %q, want a second attempt", name, rr.Code, got)
		}
		if findCookie(readCookies(rr), sessionCookie) != nil {
			t.Fatalf("%s: a session was created", name)
		}
	}

	again, _ := startLogin(t, p, "/login?redirect_url=/a/x&retry=1")
	rr := finishLogin(p, again, nil)
	if rr.Code != http.StatusBadRequest || !strings.Contains(rr.Body.String(), `href="/login?redirect_url=%2Fa%2Fx"`) {
		t.Fatalf("second failure: got %d, want 400 with a link that keeps the page: %s", rr.Code, rr.Body.String())
	}
}

func TestOIDCRejectsAnAlteredState(t *testing.T) {
	p := newTestProvider(t, newMockIDP(t, "test-client", "s", "e@x.co"))
	state, cookies := startLogin(t, p, "/login?redirect_url=/a/x&retry=1")
	parts := strings.Split(state, ".")
	parts[3] = b64.EncodeToString([]byte("/a/other"))
	if rr := finishLogin(p, strings.Join(parts, "."), cookies); rr.Code != http.StatusBadRequest {
		t.Fatalf("altered state: got %d, want 400", rr.Code)
	}
	parts[3] = b64.EncodeToString([]byte("https://evil.co"))
	if f, _ := parseState(strings.Join(parts, ".")); f.returnTo != "/" {
		t.Fatalf("an unverified state names %q", f.returnTo)
	}
	// The same key signs sessions: a state must not pass as one.
	for _, v := range []string{state, "oidc-state|" + cookies[0].Value + "|" + state} {
		req := httptest.NewRequest(http.MethodGet, "/me", nil)
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: v})
		if _, ok := p.Identify(req); ok {
			t.Fatal("a state was accepted as a session")
		}
	}
}

func TestOIDCFailurePageEscapesTheIdPsMessage(t *testing.T) {
	p := newTestProvider(t, newMockIDP(t, "test-client", "s", "e@x.co"))
	state, cookies := startLogin(t, p, "/login?redirect_url=/a/x")
	rr := finishLogin(p, state+"&error=denied&error_description="+url.QueryEscape("<script>x</script>"), cookies)
	if body := rr.Body.String(); rr.Code != http.StatusUnauthorized || strings.Contains(body, "<script>") || !strings.Contains(body, "%2Fa%2Fx") {
		t.Fatalf("got %d: %s", rr.Code, body)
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

// A real cookie jar applies the cookie's path and expiry as a browser does.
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
}
