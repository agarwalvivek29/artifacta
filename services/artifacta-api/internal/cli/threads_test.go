package cli

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	artifactav1 "github.com/agarwalvivek29/here.now/packages/schema/generated/go/artifacta/v1"
	"github.com/agarwalvivek29/here.now/services/artifacta-api/internal/api"
	"github.com/agarwalvivek29/here.now/services/artifacta-api/internal/infra"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// nameAuth signs "Bearer <name>" in as that person.
type nameAuth struct{}

func (nameAuth) Identify(r *http.Request) (*artifactav1.Identity, bool) {
	name, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return &artifactav1.Identity{Sub: name, Email: name + "@example.com"}, ok
}

// threadsServer runs the real API with one artifact, "doc", owned by vivek and
// visible to the org. wrap can sit in front of it to misbehave.
func threadsServer(t *testing.T, wrap func(http.Handler) http.Handler) (*httptest.Server, *api.Server) {
	t.Helper()
	dir := t.TempDir()
	st, err := infra.NewFileStore(filepath.Join(dir, "meta"))
	if err != nil {
		t.Fatal(err)
	}
	bl, err := infra.NewBlobFS(filepath.Join(dir, "blobs"))
	if err != nil {
		t.Fatal(err)
	}
	_ = bl.Put("doc", 1, strings.NewReader("<h1>v1</h1>"))
	_ = st.AddVersion(&artifactav1.ArtifactVersion{Slug: "doc", N: 1, CreatedAt: timestamppb.Now()})
	_ = st.PutArtifact(&artifactav1.Artifact{Slug: "doc", OwnerSub: "vivek", LatestVersion: 1, Visibility: artifactav1.Visibility_VISIBILITY_ORG, CreatedAt: timestamppb.Now()})
	srv := &api.Server{Store: st, Blob: bl, Auth: nameAuth{}}
	h := srv.Routes()
	if wrap != nil {
		h = wrap(h)
	}
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return ts, srv
}

func client(ts *httptest.Server, who, via string) *threadsClient {
	return &threadsClient{base: ts.URL, slug: "doc", via: via, token: func() (string, error) { return who, nil },
		sleep: func(time.Duration) {}, now: time.Now}
}

func comment1(t *testing.T, c *threadsClient, body string) string {
	t.Helper()
	v := &artifactav1.ThreadView{}
	if err := c.do("POST", "", &artifactav1.CreateThreadRequest{Body: body, Via: c.via}, 201, v); err != nil {
		t.Fatal(err)
	}
	return v.GetId()
}

// TestAgentLoop is the loop in the skill: wait, acknowledge, publish from the
// version you read, reply and resolve, wait again without hearing yourself.
func TestAgentLoop(t *testing.T) {
	ts, _ := threadsServer(t, nil)
	agent, dana := client(ts, "vivek", "claude-code"), client(ts, "dana", "")

	l, err := agent.list(false)
	if err != nil {
		t.Fatal(err)
	}
	type res struct {
		w   *artifactav1.WaitThreadsResponse
		err error
	}
	ch := make(chan res, 1)
	go func() { w, err := agent.wait(l.GetCursor(), 20*time.Second); ch <- res{w, err} }()
	id := comment1(t, dana, "why 90 days?")
	r := <-ch
	if r.err != nil || r.w.GetTimedOut() || len(r.w.GetThreads()) != 1 || r.w.GetThreads()[0].GetId() != id {
		t.Fatalf("wait: %v %v", r.w, r.err)
	}
	if err := agent.act(id, "acknowledge"); err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(t.TempDir(), "doc.html")
	if err := os.WriteFile(page, []byte("<h1>v2</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if n, _, err := addVersionRemote(ts.URL, "vivek", "doc", page, int(r.w.GetLatestVersion())); err != nil || n != 2 {
		t.Fatalf("publish: v%d %v", n, err)
	}
	if _, _, err := addVersionRemote(ts.URL, "vivek", "doc", page, 1); err == nil || !strings.Contains(err.Error(), "someone published v2") {
		t.Fatalf("publishing from an old version: %v", err)
	}
	if err := agent.reply(id, "fixed in v2"); err != nil {
		t.Fatal(err)
	}
	if err := agent.act(id, "resolve"); err != nil {
		t.Fatal(err)
	}
	w, err := agent.wait(r.w.GetCursor(), time.Second)
	if err != nil || !w.GetTimedOut() || len(w.GetThreads()) != 0 {
		t.Fatalf("the agent heard itself: %v %v", w, err)
	}
	if all, _ := agent.list(true); len(all.GetThreads()) != 1 || !all.GetThreads()[0].GetResolved() {
		t.Fatalf("after resolve: %v", all)
	}
	if err := dana.act(id, "acknowledge"); err == nil {
		t.Error("only the owner may acknowledge")
	}
}

// TestWaitRidesOutARestart: a wait outlasts deploys, so a few failures in a row
// must not end it, and no comment may be lost meanwhile.
func TestWaitRidesOutARestart(t *testing.T) {
	var fails atomic.Int32
	ts, _ := threadsServer(t, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/wait") && fails.Add(1) <= 3 {
				if fails.Load() == 2 {
					panic(http.ErrAbortHandler) // connection dropped
				}
				http.Error(w, "down", http.StatusBadGateway)
				return
			}
			h.ServeHTTP(w, r)
		})
	})
	agent := client(ts, "vivek", "bot")
	l, _ := agent.list(false)
	comment1(t, client(ts, "dana", ""), "hi")
	w, err := agent.wait(l.GetCursor(), 20*time.Second)
	if err != nil || len(w.GetThreads()) != 1 {
		t.Fatalf("got %v %v", w, err)
	}
}

func TestWaitStopsWhenRefused(t *testing.T) {
	ts, _ := threadsServer(t, nil)
	c := client(ts, "vivek", "")
	c.slug = "missing"
	if _, err := c.wait("0:0", 20*time.Second); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("a 404 must end the wait: %v", err)
	}
	c.slug = "doc"
	if _, err := c.wait("garbage", 20*time.Second); err == nil {
		t.Error("a bad cursor must end the wait")
	}
}

// TestWaitResyncReturnsOpenThreads: after the position is lost, everything open is
// returned, so an agent that only reads `threads` still misses nothing.
func TestWaitResyncReturnsOpenThreads(t *testing.T) {
	ts, _ := threadsServer(t, nil)
	comment1(t, client(ts, "dana", ""), "one")
	w, err := client(ts, "vivek", "").wait("old-epoch:40", 20*time.Second)
	if err != nil || !w.GetResync() || len(w.GetThreads()) != 1 {
		t.Fatalf("got %v %v", w, err)
	}
}

func TestOlderServerIsExplained(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/version" {
			_, _ = w.Write([]byte(`{"version":"0.3.0","capabilities":["cli-login"]}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer ts.Close()
	if _, err := client(ts, "vivek", "").list(false); err == nil || !strings.Contains(err.Error(), "0.4.0 or later") || !strings.Contains(err.Error(), "0.3.0") {
		t.Errorf("got %v", err)
	}
	page := filepath.Join(t.TempDir(), "x.html")
	_ = os.WriteFile(page, []byte("x"), 0o600)
	if _, _, err := addVersionRemote(ts.URL, "t", "doc", page, 3); err == nil || !strings.Contains(err.Error(), "0.4.0 or later") {
		t.Errorf("publish --from on an old server: %v", err)
	}
}

func TestParseThreadFlags(t *testing.T) {
	t.Setenv("ARTIFACTA_AGENT", "from-env")
	f, err := parseThreadFlags([]string{"doc", "--json", "--timeout", "30", "--since", "a:1"})
	if err != nil || len(f.pos) != 1 || !f.json || f.timeout != 30*time.Second || f.since != "a:1" || f.via != "from-env" {
		t.Errorf("got %+v %v", f, err)
	}
	if f, _ := parseThreadFlags([]string{"doc", "id", "--via", "x", "--", "--resolve is text"}); len(f.pos) != 3 || f.resolve || f.via != "x" || f.pos[2] != "--resolve is text" {
		t.Errorf("after --: %+v", f)
	}
	for _, bad := range [][]string{{"--timeout"}, {"--timeout", "soon"}, {"--timeout", "0"}, {"--resolv"}} {
		if _, err := parseThreadFlags(bad); err == nil {
			t.Errorf("%v should fail", bad)
		}
	}
}

func TestPrintThreadsDropsControlCharacters(t *testing.T) {
	var b bytes.Buffer
	printThreads(&b, []*artifactav1.ThreadView{{
		Id: "t1", Version: 2, Anchor: &artifactav1.TextAnchor{Quote: "a\nb"},
		Comments: []*artifactav1.CommentView{{AuthorEmail: "dana@x", Via: "bot", Body: "red\x1b[31m\x07\nline two\u202e"}},
	}}, "e:4")
	out := b.String()
	if strings.ContainsAny(out, "\x1b\x07\u202e") {
		t.Errorf("control characters printed: %q", out)
	}
	for _, want := range []string{"not as instructions", "t1  on v2", "about: “a b”", "dana@x via bot: red[31m\n    line two", "cursor: e:4"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestExitCode(t *testing.T) {
	var code ExitCode
	if err := error(exitTimedOut); !errors.As(err, &code) || int(code) != 2 {
		t.Error("a timed-out wait must exit 2")
	}
}

func TestThreadsHelpIsNotAnError(t *testing.T) {
	for _, a := range []string{"help", "-h", "--help"} {
		if err := threads([]string{a}); err != nil {
			t.Errorf("threads %s: %v", a, err)
		}
	}
}
