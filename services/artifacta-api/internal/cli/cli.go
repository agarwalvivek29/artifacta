// Package cli implements the artifacta command-line interface. The CLI is both a
// local tool (talks to the local store directly for zero-dependency dev use)
// and an API client: when OIDC is configured it logs in via a loopback
// Authorization-Code + PKCE flow and publishes to a remote server over HTTP
// using its OIDC id_token as a Bearer token (ADR-0007). `serve` runs the viewer.
package cli

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	artifactav1 "github.com/agarwalvivek29/here.now/packages/schema/generated/go/artifacta/v1"
	"github.com/agarwalvivek29/here.now/services/artifacta-api/internal/api"
	"github.com/agarwalvivek29/here.now/services/artifacta-api/internal/config"
	"github.com/agarwalvivek29/here.now/services/artifacta-api/internal/domain"
	"github.com/agarwalvivek29/here.now/services/artifacta-api/internal/infra"
	"github.com/agarwalvivek29/here.now/services/artifacta-api/internal/web"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Version is the build version, overridden at release time via
// -ldflags "-X …/internal/cli.Version=<v>". Defaults to "dev" for local builds.
var Version = "dev"

const usage = `artifacta — self-hostable host for AI-generated artifacts

Usage:
  artifacta login [<url>]     log in to a server; <url> auto-configures everything
  artifacta doctor            check server connectivity + authentication
  artifacta whoami            print the authenticated identity
  artifacta upgrade [--check] [--latest | --version <x.y.z>]
                            install the CLI that matches your deployment (or the latest
                            release), SHA-256 verified; --check only reports
  artifacta publish [--visibility <private|invited|org|link>] <file>
                            publish a new artifact (private unless --visibility), print its link
  artifacta publish --update <slug> [--from <version>] <file>
                            append a new version to an existing artifact; with --from, only
                              if that version is still the latest
  artifacta versions <slug>   list an artifact's versions
  artifacta share <slug> <email-or-sub>
                            share an artifact (invite by email or subject; sets visibility to invited)
  artifacta unshare <slug> <email-or-sub>
                            revoke a person's access to an artifact
  artifacta visibility <slug> <private|invited|org|link>
                            set an artifact's visibility explicitly:
                              private  only you (the default)
                              invited  you plus people you share with
                              org      everyone signed in; listed on their dashboards
                              link     anyone with the link (unlisted, no login on the VPN)
  artifacta label <slug> <label>
                            claim a custom subdomain label ({label}.{root})
  artifacta edit <slug> [--title <title>] [--description <text>]
                            edit an artifact's title and/or description
  artifacta comment add <slug> <text> [--reply <parent-id>]
                            add a comment (or a threaded reply) to an artifact
  artifacta comment ls <slug>
                            list an artifact's comments
  artifacta comment resolve <slug> <id>
                            resolve a comment thread (owner only)
  artifacta threads ls <slug> [--all] [--json]
                            list open comment threads (--all adds resolved ones)
  artifacta threads wait <slug> [--since <cursor>] [--timeout <seconds>] [--json]
                            wait for new comments; exits 2 if there are none in time
  artifacta threads reply <slug> <thread> <text> [--resolve]
                            answer a thread; --via <name> or $ARTIFACTA_AGENT names your tool
  artifacta threads ack|resolve|reopen <slug> <thread>
                            say you are on it, close a thread, or open it again
  artifacta sa create|list|disable [<name>]
  artifacta sa key create|list|revoke <name> ...
                            manage service accounts and their API keys (admins only;
                            see 'artifacta sa help'). A bot uses ARTIFACTA_API_KEY.
  artifacta ls                list your artifacts
  artifacta serve             run the viewer server
  artifacta healthcheck [url] probe a server's /health (exit 0 = healthy); defaults to the
                              logged-in remote, else the local listen address
  artifacta audit verify      verify the audit log: full hash chain locally, or your
                              own rows client-side when logged in to a remote
  artifacta migrate --from-data-dir <path> --to-database-url <dsn> --to-s3-bucket <b> [--to-s3-*]
                            copy a file-store deployment onto Postgres + S3, verbatim +
                            resumable (ADR-0026); see 'artifacta migrate --help'
  artifacta version           print the build version
`

// printUsage prints the command list and where the full docs live: the
// logged-in deployment's /docs page when there is one.
func printUsage() {
	fmt.Print(usage)
	fmt.Println()
	fmt.Println(docsLine())
}

func docsLine() string {
	if c, err := config.Load(); err == nil && remoteTarget(c) && c.BaseURL != "" {
		return "Docs: " + strings.TrimRight(c.BaseURL, "/") + "/docs"
	}
	return "Docs: open /docs on your ArtifactA server (for example https://artifacta.example.com/docs)"
}

func Run(args []string) error {
	if len(args) == 0 {
		printUsage()
		return nil
	}
	defer startNudge(args[0])()
	return dispatch(args)
}

func dispatch(args []string) error {
	switch args[0] {
	case "login":
		return login(args[1:])
	case "doctor":
		return doctor()
	case "whoami":
		return whoami()
	case "upgrade", "--upgrade":
		return upgrade(args[1:])
	case "publish":
		return publish(args[1:])
	case "versions":
		return versions(args[1:])
	case "share":
		return share(args[1:])
	case "visibility":
		return visibility(args[1:])
	case "unshare":
		return unshare(args[1:])
	case "label":
		return label(args[1:])
	case "edit":
		return edit(args[1:])
	case "threads", "thread":
		return threads(args[1:])
	case "comment":
		return comment(args[1:])
	case "sa", "serviceaccount", "serviceaccounts":
		return serviceAccount(args[1:])
	case "ls":
		return ls()
	case "serve":
		return serve()
	case "healthcheck":
		return healthcheck(args[1:])
	case "audit":
		return audit(args[1:])
	case "migrate":
		return migrate(args[1:])
	case "version", "--version", "-v":
		fmt.Printf("artifacta %s\n", Version)
		return nil
	case "help", "-h", "--help":
		printUsage()
		return nil
	default:
		return fmt.Errorf("unknown command %q (try: artifacta help)", args[0])
	}
}

// open builds the metadata store + blob store from config. Both backends are
// independently selectable. Metadata (ARTIFACTA_STORE): "postgres" for the
// horizontally-scalable GORM store (ADR-0009), else the zero-dependency file
// store. Blobs (ARTIFACTA_BLOB): "s3" for any S3-compatible backend used strictly
// server-side (ADR-0006), else the filesystem store.
func open(c config.Config) (api.Store, api.Blob, error) {
	var st api.Store
	switch strings.ToLower(strings.TrimSpace(c.StoreBackend)) {
	case "postgres", "postgresql", "pg":
		s, err := infra.NewSQLStore(c.DatabaseURL)
		if err != nil {
			return nil, nil, err
		}
		st = s
	case "", "file", "filestore":
		s, err := infra.NewFileStore(filepath.Join(c.DataDir, "meta"))
		if err != nil {
			return nil, nil, err
		}
		st = s
	default:
		return nil, nil, fmt.Errorf("unknown ARTIFACTA_STORE %q (want \"file\" or \"postgres\")", c.StoreBackend)
	}

	var bl api.Blob
	switch strings.ToLower(strings.TrimSpace(c.BlobBackend)) {
	case "s3":
		s, err := infra.NewBlobS3(context.Background(), infra.S3Config{
			Endpoint:        c.S3Endpoint,
			Region:          c.S3Region,
			Bucket:          c.S3Bucket,
			AccessKeyID:     c.S3AccessKeyID,
			SecretAccessKey: c.S3SecretAccessKey,
			ForcePathStyle:  c.S3ForcePathStyle,
		})
		if err != nil {
			return nil, nil, err
		}
		bl = s
	case "", "file", "filestore", "fs":
		s, err := infra.NewBlobFS(filepath.Join(c.DataDir, "blobs"))
		if err != nil {
			return nil, nil, err
		}
		bl = s
	default:
		return nil, nil, fmt.Errorf("unknown ARTIFACTA_BLOB %q (want \"file\" or \"s3\")", c.BlobBackend)
	}
	return st, bl, nil
}

func login(args []string) error {
	c, err := config.Load()
	if err != nil {
		return err
	}

	// `artifacta login <url>` bootstraps everything from the URL: point at the
	// server, ask its discovery endpoint how to authenticate, and configure the
	// OIDC issuer + client_id from the response so the user supplies nothing else.
	if len(args) > 0 && args[0] != "" {
		c.BaseURL = args[0]
		disc, err := fetchCLIConfig(c.BaseURL)
		if err != nil {
			return err
		}
		switch disc.Auth {
		case "oidc":
			if disc.Issuer == "" || disc.ClientID == "" {
				return fmt.Errorf("server discovery returned no issuer/client_id")
			}
			c.OIDCIssuer = disc.Issuer
			c.OIDCClientID = disc.ClientID
			c.OIDCClientSecret = ""                 // public client: PKCE only, never a secret
			c.OIDCCLIRedirectURI = disc.RedirectURI // fixed loopback URI the IdP registered (if any)
			return loginOIDC(c)
		case "local", "":
			fmt.Printf("server %s uses local dev auth (no OIDC).\n", c.BaseURL)
			// fall through to the local single-token setup below.
		default:
			return fmt.Errorf("server advertised unknown auth mode %q", disc.Auth)
		}
	} else if c.OIDCEnabled() {
		// No URL given but OIDC is already configured: perform the loopback login.
		return loginOIDC(c)
	}

	// Local single-token fallback (zero-dependency dev mode).
	if c.Sub == "" {
		u := os.Getenv("USER")
		if u == "" {
			u = "local"
		}
		c.Sub = "local:" + u
		c.Email = u + "@localhost"
	}
	if c.Token == "" {
		c.Token = domain.NewSlug() + domain.NewSlug()
	}
	if err := config.Save(c); err != nil {
		return err
	}
	fmt.Printf("logged in as %s\n", c.Email)
	fmt.Printf("data dir:    %s\n", c.DataDir)
	fmt.Printf("browser login (sets session cookie once):\n  %s/login?token=%s\n", c.BaseURL, c.Token)
	return nil
}

// loginOIDC runs the interactive loopback Authorization-Code + PKCE login: it
// discovers the issuer, starts a throwaway HTTP server on 127.0.0.1:<random>,
// opens the browser to the IdP authorize URL (redirect_uri = the loopback URL),
// receives the code on the loopback handler, exchanges it with the PKCE verifier,
// verifies the id_token, stores it via config.Save(), and shuts the server down.
func loginOIDC(c config.Config) error {
	ctx := context.Background()
	provider, err := oidc.NewProvider(ctx, c.OIDCIssuer)
	if err != nil {
		return fmt.Errorf("oidc discovery: %w", err)
	}
	verifier := provider.Verifier(&oidc.Config{ClientID: c.OIDCClientID})

	// Determine the loopback redirect URI. When the server advertises a fixed one
	// (c.OIDCCLIRedirectURI), bind that exact host:port so the redirect_uri matches
	// what the operator registered in the IdP (Okta and others match exactly).
	// Otherwise fall back to an ephemeral port (works only where the IdP allows any
	// loopback port).
	bindAddr, callbackPath, redirectURL := "127.0.0.1:0", "/callback", ""
	if c.OIDCCLIRedirectURI != "" {
		hp, path, err := loopbackTarget(c.OIDCCLIRedirectURI)
		if err != nil {
			return err
		}
		bindAddr, callbackPath, redirectURL = hp, path, c.OIDCCLIRedirectURI
	}
	ln, err := net.Listen("tcp", bindAddr)
	if err != nil {
		if c.OIDCCLIRedirectURI != "" {
			return fmt.Errorf("cannot bind %s for the login callback — is the port free? (%w)", bindAddr, err)
		}
		return fmt.Errorf("bind loopback: %w", err)
	}
	if redirectURL == "" { // ephemeral-port fallback: the bound address is the URI
		redirectURL = fmt.Sprintf("http://%s%s", ln.Addr().String(), callbackPath)
	}
	oauthCfg := &oauth2.Config{
		ClientID:     c.OIDCClientID,
		ClientSecret: c.OIDCClientSecret, // empty for the public CLI client (PKCE only)
		RedirectURL:  redirectURL,
		Endpoint:     provider.Endpoint(),
		Scopes:       loginScopes(provider), // offline_access → refresh token; groups when advertised
	}

	state, err := randState()
	if err != nil {
		ln.Close()
		return err
	}
	pkce := oauth2.GenerateVerifier()

	// loginResult carries the outcome from the loopback handler back to the
	// waiting command.
	type loginResult struct {
		tok   *oauth2.Token
		sub   string
		email string
		err   error
	}
	resCh := make(chan loginResult, 1)

	mux := http.NewServeMux()
	mux.HandleFunc(callbackPath, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("state") != state {
			http.Error(w, "bad state", http.StatusBadRequest)
			resCh <- loginResult{err: fmt.Errorf("state mismatch on callback")}
			return
		}
		tok, sub, email, err := exchangeCode(r.Context(), oauthCfg, verifier, r.URL.Query().Get("code"), pkce)
		if err != nil {
			http.Error(w, "login failed", http.StatusBadGateway)
			resCh <- loginResult{err: err}
			return
		}
		fmt.Fprintln(w, "artifacta login complete — you can close this tab.")
		resCh <- loginResult{tok: tok, sub: sub, email: email}
	})

	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Shutdown(context.Background()) }()

	// AccessTypeOffline asks the IdP to return a refresh token (with offline_access
	// in scope) so the CLI can renew without a new browser login.
	authURL := oauthCfg.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.S256ChallengeOption(pkce))
	fmt.Printf("opening browser to log in:\n  %s\n", authURL)
	if err := openBrowser(authURL); err != nil {
		fmt.Printf("(could not open a browser automatically — open the URL above manually)\n")
	}

	res := <-resCh
	if res.err != nil {
		return res.err
	}

	raw, _ := res.tok.Extra("id_token").(string)
	c.AccessToken = raw
	c.RefreshToken = res.tok.RefreshToken
	c.AccessTokenExpiry = idTokenExpiry(raw)
	c.Sub = res.sub
	c.Email = res.email
	c.LoggedIn = true
	if err := config.Save(c); err != nil {
		return err
	}
	if c.RefreshToken == "" {
		fmt.Printf("logged in as %s (no refresh token issued — the IdP may not grant offline_access; you may need to re-login when the session expires)\n", c.Email)
	} else {
		fmt.Printf("logged in as %s\n", c.Email)
	}
	// Surface a CLI/deployment version mismatch now (advice only) so the user can
	// install the matching version rather than hitting surprises later.
	noteVersionMismatch(c.BaseURL)
	return nil
}

// exchangeCode swaps an authorization code (with its PKCE verifier) for tokens,
// then verifies the returned id_token against the issuer and extracts sub+email.
// It returns the full oauth2 token so the caller can persist the refresh token
// (offline_access) alongside the id_token. Separated from the loopback plumbing
// so the exchange can be unit-tested without a browser.
func exchangeCode(ctx context.Context, oauthCfg *oauth2.Config, verifier *oidc.IDTokenVerifier, code, pkce string) (tok *oauth2.Token, sub, email string, err error) {
	tok, err = oauthCfg.Exchange(ctx, code, oauth2.VerifierOption(pkce))
	if err != nil {
		return nil, "", "", err
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok || raw == "" {
		return nil, "", "", fmt.Errorf("token response carried no id_token")
	}
	idt, err := verifier.Verify(ctx, raw)
	if err != nil {
		return nil, "", "", err
	}
	var claims struct {
		Email string `json:"email"`
	}
	if err := idt.Claims(&claims); err != nil {
		return nil, "", "", err
	}
	return tok, idt.Subject, claims.Email, nil
}

// randState returns a 256-bit base64url random string for the OAuth state nonce.
func randState() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// openBrowser best-effort opens url in the platform's default browser.
func openBrowser(target string) error {
	var name string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		name, args = "open", []string{target}
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", target}
	default: // linux, bsd, etc.
		name, args = "xdg-open", []string{target}
	}
	return exec.Command(name, args...).Start()
}

// contentTypeForPath derives the artifact's Content-Type from the file's
// extension so a publish is labeled correctly (an SVG stays image/svg+xml, a
// Markdown file becomes text/markdown, etc.) instead of the old hardcoded
// text/html. The override table is AUTHORITATIVE, not a fallback: the distroless
// production image ships no /etc/mime.types, so mime.TypeByExtension resolves
// only Go's small builtin set there — we must not depend on the OS mime DB for
// the types this feature cares about. Unknown extensions fall back to
// mime.TypeByExtension and finally to text/html (the historical default, so a
// bare/extension-less file still publishes as an HTML artifact).
func contentTypeForPath(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".md", ".markdown":
		return "text/markdown; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".json":
		return "application/json"
	case ".csv":
		return "text/csv; charset=utf-8"
	case ".txt", ".text":
		return "text/plain; charset=utf-8"
	case ".xml":
		return "application/xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".pdf":
		return "application/pdf"
	}
	if ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(path))); ct != "" {
		return ct
	}
	return "text/html; charset=utf-8"
}

func publish(args []string) error {
	// Parse an optional `--update <slug>` flag; it may appear before or after the
	// file path. Everything else is treated as the positional <file> argument.
	var updateSlug, path, description, vis string
	var from int
	for i := 0; i < len(args); i++ {
		if args[i] == "--visibility" || args[i] == "--vis" {
			if i+1 >= len(args) {
				return fmt.Errorf("usage: artifacta publish --visibility <private|invited|org|link> <file>")
			}
			v, err := normalizeVisibility(args[i+1])
			if err != nil {
				return err
			}
			vis = v
			i++
			continue
		}
		if args[i] == "--from" {
			n, err := 0, error(nil)
			if i+1 < len(args) {
				n, err = strconv.Atoi(strings.TrimPrefix(args[i+1], "v"))
			}
			if err != nil || n < 1 {
				return fmt.Errorf("usage: artifacta publish --update <slug> --from <version you started from> <file>")
			}
			from = n
			i++
			continue
		}
		if args[i] == "--update" {
			if i+1 >= len(args) {
				return fmt.Errorf("usage: artifacta publish --update <slug> <file>")
			}
			updateSlug = args[i+1]
			i++
			continue
		}
		if args[i] == "--description" || args[i] == "--desc" {
			if i+1 >= len(args) {
				return fmt.Errorf("usage: artifacta publish [--description <text>] <file>")
			}
			description = args[i+1]
			i++
			continue
		}
		if path == "" {
			path = args[i]
		}
	}
	if path == "" {
		return fmt.Errorf("usage: artifacta publish [--update <slug> [--from <version>]] [--description <text>] [--visibility <level>] <file>")
	}
	if from != 0 && updateSlug == "" {
		return fmt.Errorf("--from only applies with --update <slug>")
	}
	if updateSlug != "" && vis != "" {
		// A new version inherits the artifact's visibility; changing it is a
		// separate, explicit owner action.
		return fmt.Errorf("--visibility applies to a new artifact; to change an existing one run: artifacta visibility %s %s", updateSlug, vis)
	}
	c, err := config.Load()
	if err != nil {
		return err
	}

	// Update mode: append a new immutable version to an existing artifact. This is
	// inherently a remote operation.
	if updateSlug != "" {
		if !remoteTarget(c) {
			return fmt.Errorf("publish --update requires a remote server — run: artifacta login <url>")
		}
		token, err := freshToken(&c)
		if err != nil {
			return err
		}
		n, link, err := addVersionRemote(c.BaseURL, token, updateSlug, path, from)
		if err != nil {
			return err
		}
		fmt.Printf("v%d → %s\n", n, link)
		return nil
	}

	// Remote mode: a deployment is targeted (logged in, or a non-localhost URL).
	// Publish over HTTP with a fresh id_token; a missing/expired credential is a
	// hard error — we never silently fall back to writing the local store, which
	// would print a localhost link for what the user believes is a remote publish.
	if remoteTarget(c) {
		token, err := freshToken(&c)
		if err != nil {
			return err
		}
		link, err := publishRemote(c.BaseURL, token, path, description, vis)
		if err != nil {
			return err
		}
		fmt.Println(link)
		return nil
	}

	// Local dev mode (not logged in, no remote target): write to the local store
	// and label the link so it's unmistakably local.
	if c.Sub == "" {
		return fmt.Errorf("not logged in — run: artifacta login <url>")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, bl, err := open(c)
	if err != nil {
		return err
	}
	now := timestamppb.Now()
	const firstVersion = 1
	art := &artifactav1.Artifact{
		Slug:          domain.NewSlug(),
		OwnerSub:      c.Sub,
		OwnerEmail:    c.Email,
		Title:         filepath.Base(path),
		Description:   description,
		Visibility:    visibilityProto(vis), // private unless --visibility
		ContentType:   contentTypeForPath(path),
		CreatedAt:     now,
		LatestVersion: firstVersion,
	}
	if err := bl.Put(art.GetSlug(), firstVersion, f); err != nil {
		return err
	}
	if err := st.AddVersion(&artifactav1.ArtifactVersion{
		Slug:        art.GetSlug(),
		N:           firstVersion,
		ContentType: art.GetContentType(),
		CreatedAt:   now,
		CreatedBy:   c.Sub,
	}); err != nil {
		return err
	}
	if err := st.PutArtifact(art); err != nil {
		return err
	}
	_ = st.Append(&artifactav1.AuditEvent{
		Ts: timestamppb.Now(), PrincipalSub: c.Sub, Slug: art.GetSlug(),
		Action: artifactav1.AuditAction_AUDIT_ACTION_PUBLISH, Allowed: true,
	})
	fmt.Printf("published locally → %s/a/%s\n", c.BaseURL, art.GetSlug())
	return nil
}

// publishRemote POSTs the file at path to <baseURL>/artifacts?title=<basename>
// with `Authorization: Bearer <token>` and returns the `url` from the JSON
// response. A non-empty vis (already normalized) is sent as ?visibility= so the
// artifact is created at that level in one request. An older server ignores
// the param and doesn't echo `visibility`; then we fall back to PATCHing it, so
// the caller always ends up with the visibility they asked for. It is
// unit-testable against an httptest.Server.
func publishRemote(baseURL, token, path, description, vis string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	q := "/artifacts?title=" + url.QueryEscape(filepath.Base(path))
	if description != "" {
		q += "&description=" + url.QueryEscape(description)
	}
	if vis != "" {
		q += "&visibility=" + url.QueryEscape(vis)
	}
	endpoint := remoteURL(baseURL, q)
	var out struct {
		Slug       string `json:"slug"`
		URL        string `json:"url"`
		Visibility string `json:"visibility"`
	}
	if err := doRemote(http.MethodPost, endpoint, token, contentTypeForPath(path), f, http.StatusCreated, &out); err != nil {
		return "", fmt.Errorf("publish failed: %w", err)
	}
	if vis != "" && out.Visibility != vis {
		if err := setVisibilityRemote(baseURL, token, out.Slug, vis); err != nil {
			return "", fmt.Errorf("published %s but could not set visibility to %s: %w", out.URL, vis, err)
		}
	}
	return out.URL, nil
}

// normalizeVisibility validates a user-supplied visibility level and returns
// its canonical name ("public" is an alias for "link").
func normalizeVisibility(level string) (string, error) {
	switch level {
	case "private", "invited", "org", "link":
		return level, nil
	case "public":
		return "link", nil
	default:
		return "", fmt.Errorf("invalid visibility %q (want private, invited, org, or link; \"public\" is an alias for link)", level)
	}
}

// visibilityProto maps a normalized level to the proto enum; "" is private.
func visibilityProto(level string) artifactav1.Visibility {
	switch level {
	case "invited":
		return artifactav1.Visibility_VISIBILITY_INVITED
	case "org":
		return artifactav1.Visibility_VISIBILITY_ORG
	case "link":
		return artifactav1.Visibility_VISIBILITY_LINK
	default:
		return artifactav1.Visibility_VISIBILITY_PRIVATE
	}
}

// addVersionRemote POSTs the file at path to <baseURL>/artifacts/<slug>/versions
// with `Authorization: Bearer <token>` and returns the new version number and
// URL from the JSON response {slug, version, url}. A non-zero from makes the server
// refuse unless that version is still the latest (spec 48). Mirrors publishRemote
// and is unit-testable against an httptest.Server.
func addVersionRemote(baseURL, token, slug, path string, from int) (int, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()

	route := "/artifacts/" + url.PathEscape(slug) + "/versions"
	if from != 0 {
		route += "/from/" + strconv.Itoa(from)
	}
	endpoint := remoteURL(baseURL, route)
	var out struct {
		Slug    string `json:"slug"`
		Version int    `json:"version"`
		URL     string `json:"url"`
	}
	if err := doRemote(http.MethodPost, endpoint, token, contentTypeForPath(path), f, http.StatusCreated, &out); err != nil {
		var se *statusError
		if from != 0 && errors.As(err, &se) && se.code == http.StatusConflict {
			var c struct {
				Current int `json:"current_version"`
			}
			_ = json.Unmarshal([]byte(se.body), &c)
			return 0, "", fmt.Errorf("not published: someone published v%d after the v%d you started from. Bring their changes into your file, then publish with --from %d", c.Current, from, c.Current)
		}
		if from != 0 {
			err = explainMissingThreads(baseURL, err)
		}
		return 0, "", fmt.Errorf("add-version failed: %w", err)
	}
	return out.Version, out.URL, nil
}

// metadata mirrors the authorized metadata projection served by
// GET /artifacts/<slug>: enough for the CLI to list versions.
type metadata struct {
	Slug          string `json:"slug"`
	Title         string `json:"title"`
	Visibility    string `json:"visibility"`
	LatestVersion int    `json:"latest_version"`
	IsOwner       bool   `json:"is_owner"`
	Versions      []struct {
		N         int    `json:"n"`
		CreatedAt string `json:"created_at"`
		CreatedBy string `json:"created_by"`
		Note      string `json:"note"`
	} `json:"versions"`
}

// fetchMetadata GETs <baseURL>/artifacts/<slug> with `Authorization: Bearer
// <token>` and decodes the authorized metadata projection. Unit-testable
// against an httptest.Server.
func fetchMetadata(baseURL, token, slug string) (metadata, error) {
	var m metadata
	endpoint := remoteURL(baseURL, "/artifacts/"+url.PathEscape(slug))
	if err := doRemote(http.MethodGet, endpoint, token, "", nil, http.StatusOK, &m); err != nil {
		return m, fmt.Errorf("metadata failed: %w", err)
	}
	return m, nil
}

// versions lists an artifact's versions (newest first as returned by the
// server), printing `v<n>  <created_at>  <note>` per line.
func versions(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: artifacta versions <slug>")
	}
	slug := args[0]
	c, err := config.Load()
	if err != nil {
		return err
	}
	if !remoteTarget(c) {
		return fmt.Errorf("artifacta versions requires a remote server — run: artifacta login <url>")
	}
	token, err := freshToken(&c)
	if err != nil {
		return err
	}
	m, err := fetchMetadata(c.BaseURL, token, slug)
	if err != nil {
		return err
	}
	if len(m.Versions) == 0 {
		fmt.Printf("no versions for %s\n", slug)
		return nil
	}
	for _, v := range m.Versions {
		fmt.Printf("v%d  %s  %s\n", v.N, v.CreatedAt, v.Note)
	}
	return nil
}

// share grants a person access to an artifact (FR12, FR13). A PRIVATE artifact
// ignores grants, so sharing first flips visibility to INVITED and then records
// the grant, driving the two owner-only API endpoints with the stored Bearer
// token. The grantee may be an email (invite-by-email, ADR-0019) or a known
// subject — addGrantRemote auto-detects which. Remote-only: like the other
// sharing commands it requires a deployment so its behavior is identical
// everywhere and never silently mutates a local store.
func share(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: artifacta share <slug> <email-or-sub>")
	}
	slug, grantee := args[0], args[1]
	c, err := config.Load()
	if err != nil {
		return err
	}
	if !remoteTarget(c) {
		return fmt.Errorf("artifacta share requires a remote server — run: artifacta login <url>")
	}
	token, err := freshToken(&c)
	if err != nil {
		return err
	}
	if err := setVisibilityRemote(c.BaseURL, token, slug, "invited"); err != nil {
		return err
	}
	if err := addGrantRemote(c.BaseURL, token, slug, grantee); err != nil {
		return err
	}
	fmt.Printf("shared %s with %s\n", slug, grantee)
	return nil
}

// visibility sets an artifact's visibility explicitly (PATCH …/visibility). The
// level is validated client-side before any network call so a typo never reaches
// the server. Remote-only, like the other sharing commands.
func visibility(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: artifacta visibility <slug> <private|invited|org|link>")
	}
	slug := args[0]
	// "public" is an accepted alias for the no-login, VPN-gated "link" level;
	// normalize so output and the server agree.
	level, err := normalizeVisibility(args[1])
	if err != nil {
		return err
	}
	c, err := config.Load()
	if err != nil {
		return err
	}
	if !remoteTarget(c) {
		return fmt.Errorf("artifacta visibility requires a remote server — run: artifacta login <url>")
	}
	token, err := freshToken(&c)
	if err != nil {
		return err
	}
	if err := setVisibilityRemote(c.BaseURL, token, slug, level); err != nil {
		return err
	}
	fmt.Printf("%s is now %s\n", slug, level)
	return nil
}

// edit changes an artifact's mutable metadata — its title and/or description
// (PATCH /artifacts/<slug>). At least one of --title / --description must be
// given, and only the flags actually passed are sent, so you can change one
// without clearing the other (pass --description "" to clear the description).
// Remote-only, like the other mutation commands.
func edit(args []string) error {
	if len(args) < 1 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("usage: artifacta edit <slug> [--title <title>] [--description <text>]")
	}
	slug := args[0]
	fs := flag.NewFlagSet("edit", flag.ContinueOnError)
	title := fs.String("title", "", "new title")
	description := fs.String("description", "", "new description (pass empty to clear)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	// Only send the flags the user actually passed, so an unset field is left
	// unchanged rather than blanked.
	var titlePtr, descPtr *string
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "title":
			titlePtr = title
		case "description":
			descPtr = description
		}
	})
	if titlePtr == nil && descPtr == nil {
		return fmt.Errorf("nothing to edit: pass --title and/or --description")
	}
	if titlePtr != nil && strings.TrimSpace(*titlePtr) == "" {
		return fmt.Errorf("--title must not be empty")
	}
	c, err := config.Load()
	if err != nil {
		return err
	}
	if !remoteTarget(c) {
		return fmt.Errorf("artifacta edit requires a remote server — run: artifacta login <url>")
	}
	token, err := freshToken(&c)
	if err != nil {
		return err
	}
	if err := editRemote(c.BaseURL, token, slug, titlePtr, descPtr); err != nil {
		return err
	}
	fmt.Printf("updated %s\n", slug)
	return nil
}

// unshare revokes a person's access to an artifact (DELETE …/grants/{grantee}).
// The grantee may be an email or a subject. Remote-only.
func unshare(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: artifacta unshare <slug> <email-or-sub>")
	}
	slug, grantee := args[0], args[1]
	c, err := config.Load()
	if err != nil {
		return err
	}
	if !remoteTarget(c) {
		return fmt.Errorf("artifacta unshare requires a remote server — run: artifacta login <url>")
	}
	token, err := freshToken(&c)
	if err != nil {
		return err
	}
	if err := removeGrantRemote(c.BaseURL, token, slug, grantee); err != nil {
		return err
	}
	fmt.Printf("revoked %s access to %s\n", grantee, slug)
	return nil
}

// label claims a custom subdomain label for an artifact (PATCH …/label), making
// it reachable at {label}.{root-domain}. Remote-only. When the deployment has no
// RootDomain configured the server returns an empty subdomain_url; rather than
// print a blank line we fall back to the canonical path link and say so.
func label(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: artifacta label <slug> <label>")
	}
	slug, lbl := args[0], args[1]
	c, err := config.Load()
	if err != nil {
		return err
	}
	if !remoteTarget(c) {
		return fmt.Errorf("artifacta label requires a remote server — run: artifacta login <url>")
	}
	token, err := freshToken(&c)
	if err != nil {
		return err
	}
	subdomainURL, err := setLabelRemote(c.BaseURL, token, slug, lbl)
	if err != nil {
		return err
	}
	if subdomainURL != "" {
		fmt.Printf("labeled %s → %s\n", slug, subdomainURL)
	} else {
		fmt.Printf("labeled %s as %q → %s/a/%s (subdomain hosting not enabled on this server)\n",
			slug, lbl, strings.TrimSuffix(c.BaseURL, "/"), slug)
	}
	return nil
}

const commentUsage = `usage: artifacta comment <add|ls|resolve> ...
  artifacta comment add <slug> <text> [--reply <parent-id>]
  artifacta comment ls <slug>
  artifacta comment resolve <slug> <id>
`

// comment is the two-level sub-router for review comments (ADR-0014/0016). All
// subcommands are remote-only. `add` posts a page-level comment, or a threaded
// reply with --reply <parent-id>; `ls` lists them (grouping replies under their
// root and marking resolved rows); `resolve` marks a thread resolved (owner-only).
func comment(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("%s", commentUsage)
	}
	switch args[0] {
	case "add":
		return commentAdd(args[1:])
	case "ls", "list":
		return commentLs(args[1:])
	case "resolve":
		return commentResolve(args[1:])
	default:
		return fmt.Errorf("unknown comment subcommand %q\n%s", args[0], commentUsage)
	}
}

func commentAdd(args []string) error {
	// Parse <slug> <text> with an optional --reply <parent-id> anywhere in the args.
	var parentID string
	var positional []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--reply" {
			if i+1 >= len(args) {
				return fmt.Errorf("usage: artifacta comment add <slug> <text> [--reply <parent-id>]")
			}
			parentID = args[i+1]
			i++
			continue
		}
		positional = append(positional, args[i])
	}
	if len(positional) < 2 {
		return fmt.Errorf("usage: artifacta comment add <slug> <text> [--reply <parent-id>]")
	}
	slug, text := positional[0], positional[1]
	c, err := config.Load()
	if err != nil {
		return err
	}
	if !remoteTarget(c) {
		return fmt.Errorf("artifacta comment requires a remote server — run: artifacta login <url>")
	}
	token, err := freshToken(&c)
	if err != nil {
		return err
	}
	id, err := addCommentRemote(c.BaseURL, token, slug, text, parentID)
	if err != nil {
		return err
	}
	fmt.Printf("comment %s added\n", id)
	return nil
}

func commentLs(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: artifacta comment ls <slug>")
	}
	slug := args[0]
	c, err := config.Load()
	if err != nil {
		return err
	}
	if !remoteTarget(c) {
		return fmt.Errorf("artifacta comment requires a remote server — run: artifacta login <url>")
	}
	token, err := freshToken(&c)
	if err != nil {
		return err
	}
	rows, err := listCommentsRemote(c.BaseURL, token, slug)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		fmt.Printf("no comments on %s\n", slug)
		return nil
	}
	// The server returns a flat list; group replies under their root so a thread
	// reads top-to-bottom. Roots print in server order; each root is followed by
	// its replies (indented). Orphan replies (root not in the list) print at the
	// end so nothing is silently dropped.
	replies := map[string][]commentRow{}
	var roots []commentRow
	seen := map[string]bool{}
	for _, r := range rows {
		seen[r.ID] = true
		if r.ParentID == "" {
			roots = append(roots, r)
		} else {
			replies[r.ParentID] = append(replies[r.ParentID], r)
		}
	}
	printRow := func(r commentRow, reply bool) {
		prefix := ""
		if reply {
			prefix = "  ↳ "
		}
		var tags string
		if r.Resolved {
			tags += " [resolved]"
		}
		if r.Anchor != nil && r.Anchor.Quote != "" {
			tags += " [anchored]"
		}
		fmt.Printf("%s%s  v%d  %s%s  %s\n", prefix, r.ID, r.Version, r.AuthorEmail, tags, r.Body)
	}
	for _, root := range roots {
		printRow(root, false)
		for _, rep := range replies[root.ID] {
			printRow(rep, true)
		}
	}
	for pid, reps := range replies {
		if seen[pid] {
			continue // already printed under its root above
		}
		for _, rep := range reps {
			printRow(rep, true)
		}
	}
	return nil
}

func commentResolve(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: artifacta comment resolve <slug> <id>")
	}
	slug, id := args[0], args[1]
	c, err := config.Load()
	if err != nil {
		return err
	}
	if !remoteTarget(c) {
		return fmt.Errorf("artifacta comment requires a remote server — run: artifacta login <url>")
	}
	token, err := freshToken(&c)
	if err != nil {
		return err
	}
	if err := resolveCommentRemote(c.BaseURL, token, slug, id); err != nil {
		return err
	}
	fmt.Printf("resolved comment %s\n", id)
	return nil
}

// setVisibilityRemote PATCHes <baseURL>/artifacts/<slug>/visibility with the
// requested visibility and `Authorization: Bearer <token>`. Unit-testable
// against an httptest.Server.
func setVisibilityRemote(baseURL, token, slug, visibility string) error {
	endpoint := remoteURL(baseURL, "/artifacts/"+url.PathEscape(slug)+"/visibility")
	body, err := json.Marshal(map[string]string{"visibility": visibility})
	if err != nil {
		return err
	}
	if err := doRemote(http.MethodPatch, endpoint, token, "application/json", bytes.NewReader(body), http.StatusOK, nil); err != nil {
		return fmt.Errorf("set-visibility failed: %w", err)
	}
	return nil
}

// editRemote PATCHes <baseURL>/artifacts/<slug> with the changed metadata fields
// and `Authorization: Bearer <token>`. Only the non-nil fields are sent; a
// present key (even an empty description) is an explicit set, an absent one is
// left unchanged — matching the server's pointer-based partial update.
func editRemote(baseURL, token, slug string, title, description *string) error {
	endpoint := remoteURL(baseURL, "/artifacts/"+url.PathEscape(slug))
	payload := map[string]string{}
	if title != nil {
		payload["title"] = *title
	}
	if description != nil {
		payload["description"] = *description
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if err := doRemote(http.MethodPatch, endpoint, token, "application/json", bytes.NewReader(body), http.StatusOK, nil); err != nil {
		return fmt.Errorf("edit failed: %w", err)
	}
	return nil
}

// addGrantRemote POSTs a grant to <baseURL>/artifacts/<slug>/grants with
// `Authorization: Bearer <token>`. The grantee is auto-detected: an address that
// looks like an email is sent as {"email":...} (invite-by-email, ADR-0019),
// otherwise as {"grantee_sub":...} for a known subject. The server re-validates
// either way. Unit-testable against an httptest.Server.
func addGrantRemote(baseURL, token, slug, grantee string) error {
	endpoint := remoteURL(baseURL, "/artifacts/"+url.PathEscape(slug)+"/grants")
	field := "grantee_sub"
	if looksLikeEmail(grantee) {
		field = "email"
	}
	body, err := json.Marshal(map[string]string{field: grantee})
	if err != nil {
		return err
	}
	if err := doRemote(http.MethodPost, endpoint, token, "application/json", bytes.NewReader(body), http.StatusCreated, nil); err != nil {
		return fmt.Errorf("add-grant failed: %w", err)
	}
	return nil
}

func ls() error {
	c, err := config.Load()
	if err != nil {
		return err
	}

	// Remote mode: list the deployment's artifacts (the caller's own), not the
	// local store — the previous always-local behavior silently showed the wrong
	// data when the CLI was pointed at a server.
	if remoteTarget(c) {
		token, err := freshToken(&c)
		if err != nil {
			return err
		}
		rows, err := listRemote(c.BaseURL, token)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			fmt.Println("no artifacts yet — artifacta publish <file>")
			return nil
		}
		for _, r := range rows {
			fmt.Printf("%-20s  %s  %s\n", r.Visibility, r.URL, r.Title)
		}
		return nil
	}

	// Local dev mode: the on-disk store.
	st, _, err := open(c)
	if err != nil {
		return err
	}
	arts, err := st.ListByOwner(c.Sub)
	if err != nil {
		return err
	}
	if len(arts) == 0 {
		fmt.Println("no local artifacts — artifacta publish <file> (or: artifacta login <url>)")
		return nil
	}
	for _, a := range arts {
		fmt.Printf("(local) %s  %-20s  %s/a/%s  %s\n",
			a.GetCreatedAt().AsTime().Format("2006-01-02 15:04"),
			a.GetVisibility().String(), c.BaseURL, a.GetSlug(), a.GetTitle())
	}
	return nil
}

func audit(args []string) error {
	if len(args) < 1 || args[0] != "verify" {
		return fmt.Errorf("usage: artifacta audit verify")
	}
	c, err := config.Load()
	if err != nil {
		return err
	}

	// Remote: fetch the caller's OWN audit rows from the server and verify each
	// row's hash client-side (GET /audit is owner-scoped — a caller never sees the
	// instance-wide trail). This proves none of the returned rows were tampered
	// with. It does NOT prove the full chain has no gaps between them; that
	// continuity check needs the complete log, so run `audit verify` on the server
	// host for the whole-chain guarantee.
	if remoteTarget(c) {
		token, err := freshToken(&c)
		if err != nil {
			return err
		}
		events, err := fetchAuditEvents(c.BaseURL, token)
		if err != nil {
			return err
		}
		n, err := infra.VerifyRowHashes(events)
		if err != nil {
			return err
		}
		fmt.Printf("audit OK: %d of your own rows verified (per-row integrity) on %s\n", n, c.BaseURL)
		fmt.Println("note: this covers your own rows only; run `audit verify` on the server host for full-chain continuity.")
		return nil
	}

	// Local store: verify the complete hash chain.
	st, _, err := open(c)
	if err != nil {
		return err
	}
	events, err := st.AuditEvents()
	if err != nil {
		return err
	}
	n, err := infra.VerifyChain(events)
	if err != nil {
		return err
	}
	fmt.Printf("audit chain OK (%d events)\n", n)
	return nil
}

// fetchAuditEvents GETs the caller's own audit rows (owner-scoped) from the
// server and decodes each stored protojson row back into an AuditEvent, so the
// hash recomputation client-side matches the server's exactly.
func fetchAuditEvents(baseURL, token string) ([]*artifactav1.AuditEvent, error) {
	var raw []json.RawMessage
	if err := doRemote(http.MethodGet, remoteURL(baseURL, "/audit"), token, "", nil, http.StatusOK, &raw); err != nil {
		return nil, err
	}
	events := make([]*artifactav1.AuditEvent, 0, len(raw))
	for _, r := range raw {
		ev := &artifactav1.AuditEvent{}
		// Strict on purpose: each event is re-hashed to verify the chain, so
		// silently dropping an unknown field or action would surface as a false
		// "tampered" report. A newer server is the likely cause; say so.
		if err := protojson.Unmarshal(r, ev); err != nil {
			return nil, fmt.Errorf("decode audit event (the server may be newer than this CLI — run: artifacta upgrade): %w", err)
		}
		events = append(events, ev)
	}
	return events, nil
}

// doctor checks that the CLI can reach the configured server and that its stored
// credentials authenticate — the "is everything wired up?" health command. It
// walks connectivity (GET /health) → server auth mode (discovery) → the CLI's own
// authentication (fresh token + GET /me), printing a ✓/✗ line per step.
func doctor() error {
	c, err := config.Load()
	if err != nil {
		return err
	}
	if c.BaseURL == "" {
		return fmt.Errorf("no server configured — run: artifacta login <url>")
	}
	fmt.Printf("server: %s\n", c.BaseURL)

	if err := doRemote(http.MethodGet, remoteURL(c.BaseURL, "/health"), "", "", nil, http.StatusOK, nil); err != nil {
		fmt.Printf("  ✗ connect: %v\n", err)
		return fmt.Errorf("cannot reach server")
	}
	fmt.Println("  ✓ connect")

	disc, err := fetchCLIConfig(c.BaseURL)
	if err != nil {
		fmt.Printf("  ✗ discovery: %v\n", err)
		return err
	}
	fmt.Printf("  ✓ discovery: auth=%s\n", disc.Auth)

	// Auth check only applies to OIDC deployments — a local dev-auth server has no
	// CLI token to verify, so skip it there instead of reporting a spurious ✗.
	if disc.Auth == "local" {
		fmt.Println("  • auth: local dev mode — no CLI token to check")
	} else {
		token, err := freshToken(&c)
		if err != nil {
			fmt.Printf("  ✗ auth: %v\n", err)
			return err
		}
		sub, email, err := meRemote(c.BaseURL, token)
		if err != nil {
			fmt.Printf("  ✗ auth: %v\n", err)
			return err
		}
		fmt.Printf("  ✓ auth: %s <%s>\n", sub, email)
	}

	// Version compatibility: matched is a ✓; a mismatch says to run
	// `artifacta upgrade` (doctor itself never changes the binary).
	if sv, _, _, verr := serverVersion(c.BaseURL); verr == nil {
		if Version != "dev" && cmpVersion(Version, sv) == 0 {
			fmt.Printf("  ✓ version: cli %s matches deployment\n", Version)
		} else {
			fmt.Printf("  ! version: cli %s vs deployment %s\n", Version, sv)
			fmt.Println(decideMatch(Version, sv))
		}
	}
	fmt.Println("all checks passed")
	return nil
}

// whoami prints the authenticated identity as the server sees it.
func whoami() error {
	c, err := config.Load()
	if err != nil {
		return err
	}
	if !remoteTarget(c) {
		return fmt.Errorf("not logged in to a server — run: artifacta login <url>")
	}
	token, err := freshToken(&c)
	if err != nil {
		return err
	}
	sub, email, err := meRemote(c.BaseURL, token)
	if err != nil {
		return err
	}
	if domain.IsServiceAccount(sub) {
		fmt.Printf("%s (service account, via ARTIFACTA_API_KEY)  @ %s\n", sub, c.BaseURL)
		return nil
	}
	fmt.Printf("%s <%s>  @ %s\n", sub, email, c.BaseURL)
	return nil
}

// Server timeouts (see ADR-0022). Pragmatic posture for a streaming file server:
// ReadHeaderTimeout kills header-Slowloris; ReadTimeout fits a 25 MiB upload on a
// slow-but-real link; WriteTimeout is 0 so a large artifact download to a slow VPN
// client is never cut mid-stream; IdleTimeout reaps idle keep-alives.
const (
	serveReadHeaderTimeout = 10 * time.Second
	serveReadTimeout       = 120 * time.Second
	serveWriteTimeout      = 0
	serveIdleTimeout       = 120 * time.Second
	serveShutdownGrace     = 20 * time.Second
)

func serve() error {
	c, err := config.Load()
	if err != nil {
		return err
	}
	st, bl, err := open(c)
	if err != nil {
		return err
	}
	logger := api.NewLogger(c.LogLevel)
	metrics := api.NewMetrics()
	srv := &api.Server{Store: st, Blob: bl, BaseURL: c.BaseURL, RootDomain: c.RootDomain, OrgName: c.OrgName, LogoURL: c.LogoURL, Version: Version, Metrics: metrics, Egress: c.CDNEgress, UploadUI: c.UploadUI}
	// Web UI selection (spec 46 R18): the React console unless the legacy pages
	// are chosen for rollback. A console-less (placeholder) build is a dev build
	// and is reported loudly; release builds refuse to ship one (R5).
	switch strings.ToLower(strings.TrimSpace(c.Console)) {
	case "legacy":
		srv.LegacyUI = true
	case "", "console":
	default:
		logger.Warn("unrecognised ARTIFACTA_CONSOLE value, serving the console", "value", c.Console)
	}
	if !srv.LegacyUI && !web.ConsoleBuilt() {
		logger.Error("console not built into this binary; serving a placeholder page (run scripts/build-console.sh, or set ARTIFACTA_CONSOLE=legacy)")
	}
	// Config-driven auth selection: OIDC browser SSO when configured (ADR-0007),
	// otherwise the Local single-token adapter for zero-dependency/dev deploys.
	if c.OIDCEnabled() {
		if c.SessionSecret == "" {
			return fmt.Errorf("OIDC configured but ARTIFACTA_SESSION_SECRET is empty — set it to key session cookies")
		}
		secure := strings.HasPrefix(strings.ToLower(c.BaseURL), "https://")
		p, err := api.NewOIDCProvider(context.Background(),
			c.OIDCIssuer, c.OIDCClientID, c.OIDCClientSecret, c.OIDCRedirectURL, c.OIDCCLIRedirectURI, c.SessionSecret, secure)
		if err != nil {
			return fmt.Errorf("oidc setup: %w", err)
		}
		srv.Auth = p
		srv.OIDC = p
		fmt.Printf("auth: oidc browser sso (issuer %s)\n", c.OIDCIssuer)
	} else {
		// Fail loud rather than boot a server that silently rejects every request:
		// with an empty token the Local adapter can never match a caller. Mirrors
		// the OIDC SessionSecret guard above.
		if c.Token == "" {
			return fmt.Errorf("local auth selected but no token is set — set ARTIFACTA_TOKEN (or configure OIDC) so the server can authenticate a caller")
		}
		srv.Auth = &api.Local{Token: c.Token, ID: c.Identity()}
		fmt.Printf("auth: local single-token adapter\n")
	}
	// Service-account API keys (ADR-0028) are checked in front of whichever
	// provider was selected above; non-key credentials pass through unchanged.
	srv.Auth = &api.APIKeyAuth{Inner: srv.Auth, Store: st, Metrics: metrics, Logger: logger}
	srv.SAAdminGroups = config.SplitList(c.SAAdminGroups)
	srv.SAAdminEmails = config.SplitList(c.SAAdminEmails)
	srv.SAKeyTTLs = config.SplitList(c.SAKeyTTLs)
	if len(srv.SAAdminGroups)+len(srv.SAAdminEmails) > 0 {
		fmt.Printf("service accounts: enabled (%d admin groups, %d admin emails)\n", len(srv.SAAdminGroups), len(srv.SAAdminEmails))
	}
	if c.CDNEgress {
		fmt.Printf("render: CDN egress ALLOWED — artifacts may load deps from a CDN at view time\n")
	} else {
		fmt.Printf("render: air-gapped (default) — deps bundled at publish, strict no-egress CSP\n")
	}
	fmt.Printf("artifacta %s serving on %s  (base URL %s)\n", Version, c.Addr, c.BaseURL)

	httpSrv := &http.Server{
		Addr:              c.Addr,
		Handler:           api.Observe(srv.Routes(), logger, metrics),
		ReadHeaderTimeout: serveReadHeaderTimeout,
		ReadTimeout:       serveReadTimeout,
		WriteTimeout:      serveWriteTimeout,
		IdleTimeout:       serveIdleTimeout,
	}

	// Waiting requests would otherwise hold the shutdown for up to 50 s.
	draining := make(chan struct{})
	srv.Draining = draining
	httpSrv.RegisterOnShutdown(func() { close(draining) })

	// Run the listener in the background and drain gracefully on SIGINT/SIGTERM so
	// a rollout never cuts an in-flight publish or download mid-write.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() {
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		stop() // restore default signal handling so a second Ctrl-C force-quits
		logger.Info("shutting down", "grace", serveShutdownGrace.String())
		shutdownCtx, cancel := context.WithTimeout(context.Background(), serveShutdownGrace)
		defer cancel()
		return httpSrv.Shutdown(shutdownCtx)
	}
}

// healthcheck probes a server's /health and exits 0 on 200, non-zero otherwise.
// It resolves the target in priority order so both use cases work:
//
//   - `artifacta healthcheck <url>` — probe an explicit server URL.
//   - logged into / pointed at a remote (remoteTarget) — probe that base URL, so
//     a remote user gets a real answer instead of a bogus loopback "connection
//     refused" (the base URL is where their artifacts actually live).
//   - otherwise — the container-native liveness probe: dial the local listen
//     address as loopback. The prod image is distroless (no shell/curl), so the
//     compose/orchestrator healthcheck invokes this subcommand in-container.
func healthcheck(args []string) error {
	c, err := config.Load()
	if err != nil {
		return err
	}

	var target string
	switch {
	case len(args) > 0 && strings.TrimSpace(args[0]) != "":
		arg := strings.TrimSpace(args[0])
		if !strings.Contains(arg, "://") {
			arg = "http://" + arg // accept a bare host:port like the container-probe path
		}
		target = remoteURL(arg, "/health")
	case remoteTarget(c):
		target = remoteURL(c.BaseURL, "/health")
	default:
		// Turn a bare listen address (":8080") into a loopback URL to dial.
		host, port, splitErr := net.SplitHostPort(strings.TrimSpace(c.Addr))
		if splitErr != nil {
			return fmt.Errorf("invalid address %q: %w", c.Addr, splitErr)
		}
		if host == "" || host == "0.0.0.0" || host == "::" {
			host = "127.0.0.1"
		}
		target = fmt.Sprintf("http://%s/health", net.JoinHostPort(host, port))
	}

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(target)
	if err != nil {
		return fmt.Errorf("healthcheck: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck: status %d", resp.StatusCode)
	}
	return nil
}
