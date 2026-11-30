package api

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	artifactav1 "github.com/agarwalvivek29/here.now/packages/schema/generated/go/artifacta/v1"

	"github.com/agarwalvivek29/here.now/services/artifacta-api/internal/web"
)

// React console serving (ADR-0030, spec 46). The console is one index.html plus
// hashed assets under /_static/. Page routes are an explicit allowlist (R13):
// "/" and "/a/{slug}" only, so unknown paths still 404.

// staticSource is the path-restricted CSP source for console assets (R1/R2).
// Never bare 'self': /a/{slug}/raw serves publisher-chosen content types, so
// 'self' would let an injected <script src=/a/x/raw> run. An http: source also
// matches the https upgrade (CSP3), so TLS-terminating proxies are fine.
func staticSource(r *http.Request) string {
	return "http://" + r.Host + "/_static/"
}

// consolePageCSP is the strict policy for console pages that never host an
// artifact (the dashboard). No inline script; React style attributes need
// 'unsafe-inline' for styles only.
func (s *Server) consolePageCSP(r *http.Request) string {
	src := staticSource(r)
	img := "'self' data:"
	if o := logoOrigin(s.LogoURL); o != "" {
		img += " " + o
	}
	return "default-src 'none'; script-src " + src + "; style-src " + src + " 'unsafe-inline'; font-src " + src +
		"; img-src " + img + "; connect-src 'self'; frame-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'self'"
}

// viewerShellCSP is the viewer page policy. The srcdoc'd artifact inherits it,
// so it keeps today's air-gap/egress artifact policy (ADR-0023) and only adds
// the /_static source for the console's own script, style and font, 'self'
// images for shell-rendered image artifacts, and frame-ancestors (R1). This
// inheritance is the accepted shortcut recorded in ADR-0030 decision 6.
func (s *Server) viewerShellCSP(r *http.Request) string {
	src := staticSource(r)
	img := "'self' data:"
	if s.Egress {
		img = "'self' https: data:"
	}
	if o := logoOrigin(s.LogoURL); o != "" {
		img += " " + o
	}
	if s.Egress {
		return "default-src 'none'; connect-src 'self' https:; img-src " + img + "; font-src https: data: " + src +
			"; style-src 'unsafe-inline' https: " + src + "; script-src 'unsafe-inline' https: " + src +
			"; frame-src 'self'; frame-ancestors 'self'"
	}
	return "default-src 'none'; connect-src 'self'; img-src " + img + "; font-src data: " + src +
		"; style-src 'unsafe-inline' " + src + "; script-src 'unsafe-inline' " + src +
		"; frame-src 'self'; frame-ancestors 'self'"
}

// logoOrigin returns the scheme://host of an absolute http(s) logo URL so it can
// be allowed in img-src; "" for empty, relative or non-http URLs.
func logoOrigin(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func writeIndex(w http.ResponseWriter, body []byte, csp string) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", csp)
	_, _ = w.Write(body)
}

// consoleHome serves the console for "/" (HTTP 200 for everyone: the console
// asks GET /me and shows sign-in on 401, exactly like the legacy front door).
func (s *Server) consoleHome(w http.ResponseWriter, r *http.Request) {
	writeIndex(w, web.ConsoleIndex(false), s.consolePageCSP(r))
}

// consoleViewer serves the console for "/a/{slug}" with the viewer policy. It
// leaks nothing new: like the legacy static viewer it is the same 200 shell for
// every slug, and existence is only revealed by the gated JSON/raw routes.
func (s *Server) consoleViewer(w http.ResponseWriter, r *http.Request) {
	writeIndex(w, web.ConsoleIndex(true), s.viewerShellCSP(r))
}

// hashedAsset matches Vite's content-hashed file names (name-HASH.ext), which
// are safe to cache forever; anything else (theme-init.js) is revalidated.
var hashedAsset = regexp.MustCompile(`-[A-Za-z0-9_-]{8,}\.[a-z0-9]+$`)

// consoleStatic serves /_static/{path...} from the embedded build (R13).
func (s *Server) consoleStatic(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("path")
	body, ct, ok := web.ConsoleAsset(name)
	if !ok {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("X-Content-Type-Options", "nosniff")
	if hashedAsset.MatchString(name) {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "no-cache")
	}
	_, _ = w.Write(body)
}

// consoleConfig backs GET /console/config: non-secret branding and feature
// flags the console needs even before sign-in.
func (s *Server) consoleConfig(w http.ResponseWriter, _ *http.Request) {
	writeProtoJSON(w, &artifactav1.ConsoleConfig{
		OrgName:       s.OrgName,
		LogoUrl:       s.LogoURL,
		UploadEnabled: s.UploadUI,
		RootDomain:    s.RootDomain,
	})
}

// library backs GET /library: every artifact the caller can see, grouped like
// the legacy dashboard (Mine, Shared with me, Org minus the caller's own), as
// LibraryItem projections (no owner_sub, lowercase visibility; R7).
func (s *Server) library(w http.ResponseWriter, r *http.Request) {
	who, ok := s.Auth.Identify(r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	sub := who.GetSub()
	mine, err := s.Store.ListByOwner(sub)
	if err != nil {
		http.Error(w, "unavailable", http.StatusInternalServerError)
		return
	}
	shared, err := s.Store.ListByGrantee(sub)
	if err != nil {
		http.Error(w, "unavailable", http.StatusInternalServerError)
		return
	}
	org, err := s.Store.ListByVisibility(artifactav1.Visibility_VISIBILITY_ORG)
	if err != nil {
		http.Error(w, "unavailable", http.StatusInternalServerError)
		return
	}
	resp := &artifactav1.LibraryResponse{
		Mine:   make([]*artifactav1.LibraryItem, 0, len(mine)),
		Shared: make([]*artifactav1.LibraryItem, 0, len(shared)),
		Org:    make([]*artifactav1.LibraryItem, 0, len(org)),
	}
	for _, a := range mine {
		resp.Mine = append(resp.Mine, libraryItem(a, true))
	}
	for _, a := range shared {
		resp.Shared = append(resp.Shared, libraryItem(a, false))
	}
	for _, a := range org {
		if a.GetOwnerSub() == sub {
			continue
		}
		resp.Org = append(resp.Org, libraryItem(a, false))
	}
	writeProtoJSON(w, resp)
}

func libraryItem(a *artifactav1.Artifact, isOwner bool) *artifactav1.LibraryItem {
	created := ""
	if a.GetCreatedAt() != nil {
		created = a.GetCreatedAt().AsTime().UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	return &artifactav1.LibraryItem{
		Slug:          a.GetSlug(),
		Title:         a.GetTitle(),
		Description:   a.GetDescription(),
		Visibility:    visibilityLabel(a.GetVisibility()),
		LatestVersion: a.GetLatestVersion(),
		CreatedAt:     created,
		ContentType:   a.GetContentType(),
		ViaUpload:     a.GetViaUpload(),
		IsOwner:       isOwner,
		OwnerEmail:    a.GetOwnerEmail(),
	}
}

// writeProtoJSON encodes a console read model like the search endpoint does:
// proto field names and every field present, so the shape is stable.
func writeProtoJSON(w http.ResponseWriter, m proto.Message) {
	body, err := (protojson.MarshalOptions{EmitUnpopulated: true, UseProtoNames: true}).Marshal(m)
	if err != nil {
		http.Error(w, "unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}
