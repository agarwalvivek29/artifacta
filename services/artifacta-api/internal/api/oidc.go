package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	artifactav1 "github.com/agarwalvivek29/here.now/packages/schema/generated/go/artifacta/v1"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// randToken returns a 256-bit cryptographically random base64url string, used
// for the OAuth `state` nonce and browserCookie.
func randToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return b64.EncodeToString(buf), nil
}

// OIDCProvider is an Auth implementation backed by an OpenID Connect IdP. It
// implements the browser SSO half of ADR-0007 (FR6): Authorization-Code + PKCE.
//
// Flow: Login redirects the browser to the IdP with a `state` nonce and a PKCE
// challenge; Callback validates the returned state, exchanges the code (proving
// possession of the PKCE verifier), verifies the id_token against the issuer
// JWKS, and mints a stateless signed session cookie. Identify then authenticates
// subsequent requests from that cookie alone — no server-side session store.
type OIDCProvider struct {
	oauth    *oauth2.Config
	verifier *oidc.IDTokenVerifier
	sessions *Sessions
	// issuer is the OIDC issuer URL, retained so the CLI discovery endpoint can
	// hand it back to `artifacta login <url>` (the CLI re-discovers from it).
	issuer string
	// cliRedirectURI is the fixed loopback redirect URI the CLI must use (empty =
	// the CLI picks an ephemeral port). Advertised via the discovery endpoint.
	cliRedirectURI string
	// secure marks auth cookies Secure so browsers only send them over HTTPS.
	secure bool
}

// cookie names for the session and the sign-in flow.
const (
	sessionCookie = "hn_session"
	// browserCookie holds a random value that ties sign-in attempts to the
	// browser that started them. All tabs share it.
	browserCookie = "hn_oidc_browser"
)

// flowTTL is how long a sign-in may take. It is generous because the console
// starts sign-in by itself, possibly in a tab nobody is looking at yet.
const flowTTL = time.Hour

// cliScopes are the scopes the CLI requests. offline_access asks the IdP for a
// refresh token so the CLI can mint fresh id_tokens without a new browser login
// (the browser Login mints its own session cookie and does not request it).
var cliScopes = []string{oidc.ScopeOpenID, "email", "profile", "offline_access"}

// CLIAuthConfig is the body of GET /.well-known/artifacta-cli: everything
// `artifacta login <url>` needs to bootstrap the loopback PKCE flow with no
// hand-configuration. client_id is public (safe to expose); no secret is ever
// sent — the CLI is a public client authenticating with PKCE alone.
type CLIAuthConfig struct {
	Auth     string   `json:"auth"` // "oidc" or "local"
	Issuer   string   `json:"issuer,omitempty"`
	ClientID string   `json:"client_id,omitempty"`
	Scopes   []string `json:"scopes,omitempty"`
	// RedirectURI, when set, is the fixed loopback redirect URI the CLI must bind
	// and send (e.g. http://127.0.0.1:53682/callback) so it matches what the
	// operator registered in the IdP. Empty = the CLI uses an ephemeral port.
	RedirectURI string `json:"redirect_uri,omitempty"`
}

// CLILoginConfig returns the OIDC discovery info the CLI needs to log in.
func (p *OIDCProvider) CLILoginConfig() CLIAuthConfig {
	return CLIAuthConfig{
		Auth:        "oidc",
		Issuer:      p.issuer,
		ClientID:    p.oauth.ClientID,
		Scopes:      cliScopes,
		RedirectURI: p.cliRedirectURI,
	}
}

// NewOIDCProvider discovers the issuer's endpoints/JWKS and builds a provider.
// clientSecret and redirectURL come from config/env; sessionSecret keys the
// signed session + flow cookies. secure controls the Secure cookie attribute
// (true in real HTTPS deploys).
func NewOIDCProvider(ctx context.Context, issuer, clientID, clientSecret, redirectURL, cliRedirectURI, sessionSecret string, secure bool) (*OIDCProvider, error) {
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, err
	}
	return &OIDCProvider{
		oauth: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Endpoint:     provider.Endpoint(),
			Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
		},
		verifier:       provider.Verifier(&oidc.Config{ClientID: clientID}),
		sessions:       NewSessions(sessionSecret),
		issuer:         issuer,
		cliRedirectURI: cliRedirectURI,
		secure:         secure,
	}, nil
}

// Identify authenticates a request. It prefers the browser hn_session cookie;
// failing that it accepts a CLI-supplied OIDC id_token as `Authorization: Bearer
// <id_token>`, verified against the SAME issuer JWKS/audience the browser flow
// uses (a self-contained single-app system per ADR-0007). It fails closed: a
// missing, malformed, tampered, or expired credential yields (nil, false).
func (p *OIDCProvider) Identify(r *http.Request) (*artifactav1.Identity, bool) {
	// Cookie path first (browser SSO).
	if c, err := r.Cookie(sessionCookie); err == nil {
		if sub, email, ok := p.sessions.ParseSession(c.Value); ok && sub != "" {
			return &artifactav1.Identity{Sub: sub, Email: email}, true
		}
	}
	// Bearer path (CLI API client): verify the id_token against the issuer.
	if tok := bearer(r); tok != "" {
		if id, ok := p.identifyBearer(r.Context(), tok); ok {
			return id, true
		}
	}
	return nil, false
}

// identifyBearer verifies a raw OIDC id_token (signature via JWKS, plus
// iss/aud/exp) and returns the Identity carried by its sub/email claims. It
// fails closed on any verification or claim-extraction error.
func (p *OIDCProvider) identifyBearer(ctx context.Context, raw string) (*artifactav1.Identity, bool) {
	idToken, err := p.verifier.Verify(ctx, raw)
	if err != nil || idToken.Subject == "" {
		return nil, false
	}
	var claims struct {
		Email string `json:"email"`
		// groups and email_verified are decoded leniently (ADR-0028): their shape
		// varies by IdP, and a surprising shape must never fail the whole login.
		Groups        json.RawMessage `json:"groups"`
		EmailVerified json.RawMessage `json:"email_verified"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return nil, false
	}
	id := &artifactav1.Identity{Sub: idToken.Subject, Email: claims.Email}
	id.Groups, id.GroupsClaimPresent = parseGroupsClaim(claims.Groups)
	id.EmailUnverified = claimIsFalse(claims.EmailVerified)
	return id, true
}

// parseGroupsClaim reads a `groups` claim sent as an array of strings or, as
// some IdPs do for a single group, a plain string. present is false when the
// claim is absent (a login from before the CLI requested the groups scope) or
// unparseable, so the caller is never treated as a member of anything it can't
// prove.
func parseGroupsClaim(raw json.RawMessage) (groups []string, present bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, false
	}
	if err := json.Unmarshal(raw, &groups); err == nil {
		return groups, true
	}
	var one string
	if err := json.Unmarshal(raw, &one); err == nil {
		return []string{one}, true
	}
	return nil, false
}

// claimIsFalse reports whether a boolean claim is explicitly false (as a JSON
// bool or the string "false"). Absent or anything else is not false.
func claimIsFalse(raw json.RawMessage) bool {
	var b bool
	if err := json.Unmarshal(raw, &b); err == nil {
		return !b
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strings.EqualFold(strings.TrimSpace(s), "false")
	}
	return false
}

// Login begins the Authorization-Code + PKCE flow. It makes sure the browser
// holds a browserCookie, and redirects to the IdP authorize endpoint with a
// state bound to that cookie (see newState) and the S256 code challenge.
func (p *OIDCProvider) Login(w http.ResponseWriter, r *http.Request) {
	browser, ok := browserID(r)
	if !ok {
		var err error
		if browser, err = randToken(); err != nil {
			http.Error(w, "login unavailable", http.StatusInternalServerError)
			return
		}
	}
	nonce, err := randToken()
	if err != nil {
		http.Error(w, "login unavailable", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: browserCookie, Value: browser, Path: "/", MaxAge: int(flowTTL.Seconds()),
		HttpOnly: true, Secure: p.secure, SameSite: http.SameSiteLaxMode,
	})
	state := p.newState(browser, flowState{
		nonce:    nonce,
		expires:  time.Now().Add(flowTTL).Unix(),
		retried:  r.URL.Query().Get(retryParam) == "1",
		returnTo: requestedRedirect(r),
	})
	authorize := p.oauth.AuthCodeURL(state, oauth2.AccessTypeOnline, oauth2.S256ChallengeOption(p.pkceVerifier(browser, state)))
	http.Redirect(w, r, authorize, http.StatusFound)
}

// Callback completes the flow. It checks that the returned state was issued to
// this browser, exchanges the code together with the PKCE verifier, verifies
// the id_token against the issuer JWKS and its claims (iss/aud/exp), extracts
// sub+email, mints the session cookie, and redirects to the page the sign-in
// started from ("/" by default).
func (p *OIDCProvider) Callback(w http.ResponseWriter, r *http.Request) {
	// This check defends against CSRF on the callback.
	state := r.URL.Query().Get("state")
	flow, parsed := parseState(state)
	browser, ok := browserID(r)
	if !parsed || !ok || !p.stateIssuedTo(browser, state) || time.Now().Unix() >= flow.expires {
		// The attempt took too long, or another tab replaced the cookie while both
		// were starting. Start over once: the IdP usually answers without asking
		// again. Nothing from the unverified state is trusted beyond a safe path.
		if parsed && !flow.retried {
			redirectToPage(w, loginPath(flow.returnTo)+"&"+retryParam+"=1")
			return
		}
		signinFailed(w, http.StatusBadRequest, "This sign-in expired, or your browser is blocking cookies for this site (bad state).", flow.returnTo)
		return
	}

	// An IdP that refuses the request (user denied consent, invalid scope, IdP
	// outage, …) redirects back with ?error=<code>, usually ?error_description=
	// <text>, and NO authorization code (RFC 6749 §4.1.2.1). Surface those —
	// otherwise the flow falls through to exchanging an absent code and reports a
	// misleading "token exchange failed". State is validated above first, so this
	// only trusts an error returned on our own CSRF-checked flow.
	if oauthErr := r.URL.Query().Get("error"); oauthErr != "" {
		signinFailed(w, http.StatusUnauthorized, "login failed: "+oauthErrorMessage(oauthErr, r.URL.Query().Get("error_description")), flow.returnTo)
		return
	}

	// Exchange the code; the PKCE verifier proves this client started the flow.
	tok, err := p.oauth.Exchange(r.Context(), r.URL.Query().Get("code"), oauth2.VerifierOption(p.pkceVerifier(browser, state)))
	if err != nil {
		signinFailed(w, http.StatusBadGateway, "login failed: "+exchangeErrorMessage(err), flow.returnTo)
		return
	}
	rawID, ok := tok.Extra("id_token").(string)
	if !ok || rawID == "" {
		signinFailed(w, http.StatusBadGateway, "login failed: no id_token", flow.returnTo)
		return
	}

	// Verify signature (JWKS), issuer, audience, and expiry.
	idToken, err := p.verifier.Verify(r.Context(), rawID)
	if err != nil {
		signinFailed(w, http.StatusUnauthorized, "login failed: invalid id_token", flow.returnTo)
		return
	}
	var claims struct {
		Email string `json:"email"`
	}
	if err := idToken.Claims(&claims); err != nil {
		signinFailed(w, http.StatusUnauthorized, "login failed: invalid claims", flow.returnTo)
		return
	}

	// Success. browserCookie stays until it expires: other tabs may be mid-flow.
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: p.sessions.NewSession(idToken.Subject, claims.Email),
		Path: "/", HttpOnly: true, Secure: p.secure, SameSite: http.SameSiteLaxMode,
	})
	redirectToPage(w, flow.returnTo)
}

// retryParam marks a /login that Callback started after a stale attempt, so that
// it happens at most once.
const retryParam = "retry"

// flowState is what a sign-in attempt carries through the IdP in `state`.
type flowState struct {
	nonce    string
	expires  int64
	retried  bool
	returnTo string
}

// browserID returns the browserCookie's value if it has the shape Login gives it.
func browserID(r *http.Request) (string, bool) {
	c, err := r.Cookie(browserCookie)
	if err != nil {
		return "", false
	}
	raw, err := b64.DecodeString(c.Value)
	return c.Value, err == nil && len(raw) == 32
}

// newState encodes f as "<nonce>.<expiry>.<retried>.<base64url path>.<sig>". The
// signature covers the browser's cookie value, so a state is only accepted from
// the browser it was issued to. Carrying the attempt here rather than in cookies
// lets any number of tabs sign in at once.
func (p *OIDCProvider) newState(browser string, f flowState) string {
	retried := "0"
	if f.retried {
		retried = "1"
	}
	msg := strings.Join([]string{f.nonce, strconv.FormatInt(f.expires, 10), retried, b64.EncodeToString([]byte(f.returnTo))}, ".")
	return msg + "." + p.stateSignature(browser, msg)
}

// parseState decodes a state WITHOUT verifying it; see stateIssuedTo. returnTo is
// always safe to redirect to.
func parseState(state string) (f flowState, ok bool) {
	f.returnTo = "/"
	parts := strings.Split(state, ".")
	if len(parts) != 5 {
		return f, false
	}
	expires, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return f, false
	}
	page, err := b64.DecodeString(parts[3])
	if err != nil {
		return f, false
	}
	return flowState{nonce: parts[0], expires: expires, retried: parts[2] != "0", returnTo: safeRedirect(string(page))}, true
}

// stateIssuedTo reports whether Login issued state to the browser.
func (p *OIDCProvider) stateIssuedTo(browser, state string) bool {
	i := strings.LastIndexByte(state, '.')
	return i >= 0 && hmac.Equal([]byte(state[i+1:]), []byte(p.stateSignature(browser, state[:i])))
}

// stateSignature and pkceVerifier use the key that also signs sessions. Neither
// message can be a session's "sub|email|expiry": the last field always contains
// dots, so it is never a valid expiry.
func (p *OIDCProvider) stateSignature(browser, msg string) string {
	return p.sessions.sign("oidc-state|" + browser + "|" + msg)
}

// pkceVerifier derives the attempt's PKCE verifier. Only this server can compute
// it, so it needs no storage and never reaches the browser.
func (p *OIDCProvider) pkceVerifier(browser, state string) string {
	return p.sessions.sign("oidc-pkce|" + browser + "|" + state)
}

// loginPath is the /login URL that returns to page.
func loginPath(page string) string {
	return "/login?" + redirectParam + "=" + url.QueryEscape(page)
}

// signinFailed renders a failed sign-in with a way to try again that still leads
// to the page the user wanted. No script; the CSP only allows inline styles.
func signinFailed(w http.ResponseWriter, status int, msg, returnTo string) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Sign-in failed · ArtifactA</title></head>
<body style="margin:0;min-height:100vh;display:grid;place-items:center;background:#f5f6f8;color:#0f1726;font:15px system-ui,sans-serif">
<main style="width:min(92vw,380px);box-sizing:border-box;background:#fff;border:1px solid #e1e4ea;border-radius:16px;padding:28px;display:flex;flex-direction:column;gap:14px">
<h1 style="margin:0;font:400 28px Georgia,serif">You’re not signed in</h1>
<p style="margin:0;color:#4a5366;line-height:1.5;overflow-wrap:anywhere">` + html.EscapeString(msg) + `</p>
<a href="` + html.EscapeString(loginPath(returnTo)) + `" style="display:grid;place-items:center;height:44px;border-radius:10px;background:#2f56d9;color:#ffffff;font-weight:500;text-decoration:none">Sign in again</a>
</main></body></html>`))
}

// oauthErrorMessage renders an OAuth 2.0 error (RFC 6749) for a text/plain
// or HTML response: the error code plus its human-readable description when present. Both
// values originate from the IdP; signinFailed escapes them, and this clamps and de-controls them so a hostile
// or oversized value can neither bloat the response nor inject control characters.
func oauthErrorMessage(code, desc string) string {
	code = sanitizeOAuthField(code, 64)
	desc = sanitizeOAuthField(desc, 256)
	switch {
	case code == "" && desc == "":
		return "unspecified error"
	case desc == "":
		return code
	case code == "":
		return desc
	default:
		return code + ": " + desc
	}
}

// exchangeErrorMessage surfaces the token endpoint's own error/description when
// the code exchange is rejected — oauth2 parses that JSON body (RFC 6749 §5.2)
// into *oauth2.RetrieveError — and falls back to the generic message for
// transport-level failures that carry no structured OAuth error.
func exchangeErrorMessage(err error) string {
	var re *oauth2.RetrieveError
	if errors.As(err, &re) && (re.ErrorCode != "" || re.ErrorDescription != "") {
		return "token exchange rejected: " + oauthErrorMessage(re.ErrorCode, re.ErrorDescription)
	}
	return "token exchange failed"
}

// sanitizeOAuthField trims an IdP-supplied string, collapses any control
// characters (including CR/LF) to spaces, and truncates it on a rune boundary so
// it is safe and tidy to echo back to the browser.
func sanitizeOAuthField(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.TrimSpace(s))
	if r := []rune(s); len(r) > max {
		return strings.TrimSpace(string(r[:max])) + "…"
	}
	return s
}
