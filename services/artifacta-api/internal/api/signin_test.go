package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	artifactav1 "github.com/agarwalvivek29/here.now/packages/schema/generated/go/artifacta/v1"
)

// The console's "Continue with SSO" links to /login. Without OIDC that is the
// local token sign-in, which used to set an empty cookie and dead-end on
// /health ("ok").
func TestLocalLoginShowsATokenFormInsteadOfHealth(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), &Local{Token: "tok", ID: &artifactav1.Identity{Sub: "local:me"}})
	rr := get(t, srv.Routes(), "/login")
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `name="token"`) {
		t.Fatalf("GET /login: got %d, want the token form", rr.Code)
	}
	if loc := rr.Header().Get("Location"); loc != "" {
		t.Fatalf("GET /login redirected to %q", loc)
	}
	if len(rr.Result().Cookies()) != 0 {
		t.Fatal("GET /login without a token must not set a cookie")
	}
	if !strings.Contains(rr.Header().Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatal("sign-in form must carry a strict CSP")
	}
}

func TestLocalLoginRejectsAWrongToken(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), &Local{Token: "tok", ID: &artifactav1.Identity{Sub: "local:me"}})
	rr := get(t, srv.Routes(), "/login?token=nope")
	if rr.Code != http.StatusUnauthorized || len(rr.Result().Cookies()) != 0 {
		t.Fatalf("wrong token: got %d with %d cookies, want 401 and none", rr.Code, len(rr.Result().Cookies()))
	}
	if !strings.Contains(rr.Body.String(), "not valid") {
		t.Fatal("wrong token: no error message")
	}
}

func TestLocalLoginWithTheTokenSignsInAndReturnsToTheConsole(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), &Local{Token: "tok", ID: &artifactav1.Identity{Sub: "local:me", Email: "me@x.co"}})
	h := srv.Routes()
	rr := get(t, h, "/login?token=tok")
	if rr.Code != http.StatusFound || rr.Header().Get("Location") != "/" {
		t.Fatalf("got %d → %q, want 302 → /", rr.Code, rr.Header().Get("Location"))
	}
	var sess *http.Cookie
	for _, c := range rr.Result().Cookies() {
		if c.Name == "hn_session" {
			sess = c
		}
	}
	if sess == nil || sess.Value != "tok" || !sess.HttpOnly {
		t.Fatalf("session cookie = %+v", sess)
	}
	req := httptest.NewRequest(http.MethodGet, "http://here.now/me", nil)
	req.AddCookie(sess)
	me := httptest.NewRecorder()
	h.ServeHTTP(me, req)
	if me.Code != http.StatusOK || !strings.Contains(me.Body.String(), "me@x.co") {
		t.Fatalf("/me after sign-in: got %d %s", me.Code, me.Body.String())
	}
}

// Full SSO through the server's own routes: the console's /login link starts
// OIDC, the IdP callback mints the session, and the console's first call
// (GET /me) and its library (GET /library) then succeed.
func TestOIDCSignInReachesTheConsole(t *testing.T) {
	idp := newMockIDP(t, "test-client", "oidc-sub-7", "dana@example.com")
	p := newTestProvider(t, idp)
	srv := newTestServer(t, t.TempDir(), p)
	srv.OIDC = p
	h := srv.Routes()

	login := get(t, h, "/login")
	if login.Code != http.StatusFound || !strings.HasPrefix(login.Header().Get("Location"), idp.server.URL+"/authorize") {
		t.Fatalf("/login: got %d → %q, want a redirect to the IdP", login.Code, login.Header().Get("Location"))
	}
	flow := readCookies(login)
	state := cookieValueOpened(t, p, flow, stateCookie)

	cb := httptest.NewRequest(http.MethodGet, "http://here.now/callback?state="+state+"&code=mock-code", nil)
	for _, c := range flow {
		cb.AddCookie(c)
	}
	cbRR := httptest.NewRecorder()
	h.ServeHTTP(cbRR, cb)
	if cbRR.Code != http.StatusFound || cbRR.Header().Get("Location") != "/" {
		t.Fatalf("/callback: got %d → %q, want 302 → /", cbRR.Code, cbRR.Header().Get("Location"))
	}
	sess := findCookie(readCookies(cbRR), sessionCookie)
	if sess == nil {
		t.Fatal("callback set no session cookie")
	}

	for path, want := range map[string]string{"/": "<html", "/me": "dana@example.com", "/library": `"mine"`} {
		req := httptest.NewRequest(http.MethodGet, "http://here.now"+path, nil)
		req.AddCookie(sess)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("GET %s after SSO: got %d, body %.200s", path, rr.Code, rr.Body.String())
		}
	}
}
