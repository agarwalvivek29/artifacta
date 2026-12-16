package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	artifactav1 "github.com/agarwalvivek29/here.now/packages/schema/generated/go/artifacta/v1"
)

// addVersionBody appends payload as a new version and returns the status, the
// assigned version number and the raw response body.
func addVersionBody(h http.Handler, slug, query, payload string) (int, int32, string) {
	req := httptest.NewRequest(http.MethodPost, "/artifacts/"+slug+"/versions"+query, strings.NewReader(payload))
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	var out struct {
		Version int32 `json:"version"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	return rr.Code, out.Version, rr.Body.String()
}

// TestConcurrentVersionsKeepTheirBytes: versions are immutable (ADR-0013), so
// publishes racing on one artifact must each get their own number and serve
// exactly the bytes they were sent.
func TestConcurrentVersionsKeepTheirBytes(t *testing.T) {
	owner := &artifactav1.Identity{Sub: "local:owner", Email: "owner@localhost"}
	srv := newTestServer(t, t.TempDir(), fakeAuth{id: owner, ok: true})
	h := srv.Routes()
	slug := publishAs(t, h, "v1")

	const n = 12
	var (
		mu  sync.Mutex
		got = map[int32]string{}
		wg  sync.WaitGroup
	)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			payload := fmt.Sprintf("payload-%d", i)
			code, v, body := addVersionBody(h, slug, "", payload)
			if code != http.StatusCreated {
				t.Errorf("publish %d: got %d (%s)", i, code, body)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			if prev, dup := got[v]; dup {
				t.Errorf("version %d given to both %q and %q", v, prev, payload)
			}
			got[v] = payload
		}()
	}
	wg.Wait()
	for v, want := range got {
		if code, body := getRaw(t, h, fmt.Sprintf("/a/%s/v/%d/raw", slug, v), ""); code != http.StatusOK || body != want {
			t.Errorf("v%d: got (%d, %q), want %q", v, code, body, want)
		}
	}
	if art, _, _ := srv.Store.GetArtifact(slug); art.GetLatestVersion() != n+1 {
		t.Errorf("latest_version: got %d, want %d", art.GetLatestVersion(), n+1)
	}
}

// TestMetadataEditsDoNotUndoAPublish: visibility and title edits rewrite the
// artifact record, so they must not race a publish and restore an old
// latest_version.
func TestMetadataEditsDoNotUndoAPublish(t *testing.T) {
	owner := &artifactav1.Identity{Sub: "local:owner", Email: "owner@localhost"}
	srv := newTestServer(t, t.TempDir(), fakeAuth{id: owner, ok: true})
	h := srv.Routes()
	slug := publishAs(t, h, "v1")

	patch := func(path, body string) {
		req := httptest.NewRequest(http.MethodPatch, "/artifacts/"+slug+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code >= 300 {
			t.Errorf("PATCH %s: got %d (%s)", path, rr.Code, rr.Body.String())
		}
	}
	const n = 10
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(3)
		go func() { defer wg.Done(); addVersionBody(h, slug, "", fmt.Sprintf("p%d", i)) }()
		go func() { defer wg.Done(); patch("/visibility", `{"visibility":"org"}`) }()
		go func() { defer wg.Done(); patch("", fmt.Sprintf(`{"title":"t%d"}`, i)) }()
	}
	wg.Wait()
	art, _, _ := srv.Store.GetArtifact(slug)
	if art.GetLatestVersion() != n+1 {
		t.Errorf("latest_version: got %d, want %d", art.GetLatestVersion(), n+1)
	}
	if art.GetVisibility() != artifactav1.Visibility_VISIBILITY_ORG {
		t.Errorf("visibility edit lost: %v", art.GetVisibility())
	}
}

// TestBaseVersionConflict: a publisher that says which version it started from
// is refused when someone else published since, and nothing is stored.
func TestBaseVersionConflict(t *testing.T) {
	owner := &artifactav1.Identity{Sub: "local:owner", Email: "owner@localhost"}
	srv := newTestServer(t, t.TempDir(), fakeAuth{id: owner, ok: true})
	h := srv.Routes()
	slug := publishAs(t, h, "v1")

	if code, v, body := addVersionBody(h, slug, "?base_version=1", "v2"); code != http.StatusCreated || v != 2 {
		t.Fatalf("matching base: got %d v%d (%s)", code, v, body)
	}
	code, _, body := addVersionBody(h, slug, "?base_version=1", "late")
	if code != http.StatusConflict {
		t.Fatalf("stale base: got %d, want 409 (%s)", code, body)
	}
	var conflict struct {
		Code           string `json:"code"`
		CurrentVersion int32  `json:"current_version"`
	}
	if err := json.Unmarshal([]byte(body), &conflict); err != nil || conflict.Code != "version_conflict" || conflict.CurrentVersion != 2 {
		t.Fatalf("conflict body: %q (err %v)", body, err)
	}
	if vs, _ := srv.Store.Versions(slug); len(vs) != 2 {
		t.Fatalf("a refused publish stored a version: %d", len(vs))
	}
	for _, bad := range []string{"?base_version=x", "?base_version=0", "?base_version=-1"} {
		if code, _, _ := addVersionBody(h, slug, bad, "x"); code != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", bad, code)
		}
	}
}
