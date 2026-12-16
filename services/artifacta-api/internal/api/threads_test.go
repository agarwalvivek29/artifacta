package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	artifactav1 "github.com/agarwalvivek29/here.now/packages/schema/generated/go/artifacta/v1"
	"google.golang.org/protobuf/encoding/protojson"
)

// subAuth signs a request in as the X-Test-Sub header, so one server can serve
// several people.
type subAuth struct{}

func (subAuth) Identify(r *http.Request) (*artifactav1.Identity, bool) {
	sub := r.Header.Get("X-Test-Sub")
	if sub == "" {
		return nil, false
	}
	return &artifactav1.Identity{Sub: "sub-of-" + sub, Email: sub + "@example.com"}, true
}

type threadsEnv struct {
	t    *testing.T
	srv  *Server
	h    http.Handler
	slug string
}

// newThreadsEnv publishes an artifact owned by "owner" and shared with "viewer".
func newThreadsEnv(t *testing.T, vis artifactav1.Visibility) *threadsEnv {
	t.Helper()
	srv := newTestServer(t, t.TempDir(), subAuth{})
	srv.waitPoll, srv.waitBurst = 10*time.Millisecond, 40*time.Millisecond
	e := &threadsEnv{t: t, srv: srv, h: srv.Routes()}
	code, body := e.do("owner", "POST", "/artifacts?title=Doc", "<h1>v1</h1>")
	var out struct{ Slug string }
	if err := json.Unmarshal([]byte(body), &out); err != nil || code != 201 {
		t.Fatalf("publish: %d %s", code, body)
	}
	e.slug = out.Slug
	if err := srv.Store.AddGrant(&artifactav1.Grant{Slug: e.slug, GranteeSub: "sub-of-viewer"}); err != nil {
		t.Fatal(err)
	}
	e.setVisibility(vis)
	return e
}

func (e *threadsEnv) setVisibility(v artifactav1.Visibility) {
	art, _, _ := e.srv.Store.GetArtifact(e.slug)
	art.Visibility = v
	if err := e.srv.Store.PutArtifact(art); err != nil {
		e.t.Fatal(err)
	}
}

func (e *threadsEnv) do(who, method, path, body string) (int, string) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if who != "" {
		req.Header.Set("X-Test-Sub", who)
	}
	rr := httptest.NewRecorder()
	e.h.ServeHTTP(rr, req)
	return rr.Code, rr.Body.String()
}

func (e *threadsEnv) path(suffix string) string { return "/artifacts/" + e.slug + "/threads" + suffix }

func (e *threadsEnv) start(who, body string) *artifactav1.ThreadView {
	e.t.Helper()
	code, out := e.do(who, "POST", e.path(""), body)
	v := &artifactav1.ThreadView{}
	if err := protojson.Unmarshal([]byte(out), v); err != nil || code != 201 {
		e.t.Fatalf("start thread as %s: %d %s", who, code, out)
	}
	return v
}

func (e *threadsEnv) list(who, query string) *artifactav1.ListThreadsResponse {
	e.t.Helper()
	code, out := e.do(who, "GET", e.path(query), "")
	l := &artifactav1.ListThreadsResponse{}
	if err := protojson.Unmarshal([]byte(out), l); err != nil || code != 200 {
		e.t.Fatalf("list as %s: %d %s", who, code, out)
	}
	return l
}

type waited struct {
	code int
	body string
	resp *artifactav1.WaitThreadsResponse
	took time.Duration
}

func (e *threadsEnv) wait(who, query string) <-chan waited {
	ch := make(chan waited, 1)
	go func() {
		start := time.Now()
		code, out := e.do(who, "GET", e.path("/wait?"+query), "")
		w := waited{code: code, body: out, resp: &artifactav1.WaitThreadsResponse{}, took: time.Since(start)}
		if code == 200 {
			_ = protojson.Unmarshal([]byte(out), w.resp)
		}
		ch <- w
	}()
	return ch
}

func (e *threadsEnv) get(ch <-chan waited) waited {
	e.t.Helper()
	select {
	case w := <-ch:
		return w
	case <-time.After(10 * time.Second):
		e.t.Fatal("wait did not return")
		return waited{}
	}
}

func TestThreadLifecycle(t *testing.T) {
	e := newThreadsEnv(t, artifactav1.Visibility_VISIBILITY_INVITED)
	v := e.start("viewer", `{"body":" why 90 days? ","anchor":{"quote":"90 days","prefix":"last ","suffix":" of"},"via":"web"}`)
	if v.GetVersion() != 1 || v.GetAnchor().GetQuote() != "90 days" || len(v.GetComments()) != 1 || v.GetComments()[0].GetBody() != "why 90 days?" || !v.GetCanResolve() {
		t.Fatalf("new thread: %v", v)
	}
	if code, out := e.do("owner", "POST", e.path("/"+v.GetId()+"/acknowledge"), `{"via":"claude-code"}`); code != 200 || !strings.Contains(out, `"claude-code"`) {
		t.Fatalf("acknowledge: %d %s", code, out)
	}
	if code, out := e.do("owner", "POST", e.path("/"+v.GetId()+"/comments"), `{"body":"fixed in v2","via":"claude-code"}`); code != 201 {
		t.Fatalf("reply: %d %s", code, out)
	}
	got := e.list("viewer", "").GetThreads()[0]
	if len(got.GetComments()) != 2 || got.GetComments()[1].GetVia() != "claude-code" || got.GetComments()[1].GetIsMe() || !got.GetComments()[0].GetIsMe() {
		t.Fatalf("after reply: %v", got)
	}
	if code, _ := e.do("owner", "POST", e.path("/"+v.GetId()+"/resolve"), ""); code != 200 {
		t.Fatalf("resolve with an empty body: %d", code)
	}
	got = e.list("owner", "?status=resolved").GetThreads()[0]
	if !got.GetResolved() || got.GetResolvedBy() != "owner@example.com" || got.GetResolvedAt() == nil {
		t.Fatalf("resolved: %v", got)
	}
	if n := len(e.list("owner", "?status=open").GetThreads()); n != 0 {
		t.Fatalf("open threads: %d, want 0", n)
	}
	if code, _ := e.do("viewer", "POST", e.path("/"+v.GetId()+"/reopen"), "{}"); code != 200 {
		t.Fatal("the author may reopen")
	}
	got = e.list("owner", "?status=open").GetThreads()[0]
	if got.GetResolved() || got.GetResolvedBy() != "" || got.GetAcknowledgedAt() != nil {
		t.Fatalf("reopened: %v", got)
	}
	// Resolving while reopened by someone on 0.3, which knows nothing of threads.
	if code, _ := e.do("owner", "POST", "/artifacts/"+e.slug+"/comments/"+v.GetId()+"/resolve", ""); code != 200 {
		t.Fatal("legacy resolve")
	}
	if got = e.list("owner", "").GetThreads()[0]; !got.GetResolved() {
		t.Fatal("a resolve through the legacy route must count")
	}
}

// TestThreadAccessMatrix is the table in spec 48.
func TestThreadAccessMatrix(t *testing.T) {
	type row struct{ read, write, resolve, ack int }
	for _, c := range []struct {
		vis  artifactav1.Visibility
		who  string
		want row
	}{
		{artifactav1.Visibility_VISIBILITY_INVITED, "", row{404, 404, 404, 404}},
		{artifactav1.Visibility_VISIBILITY_INVITED, "stranger", row{404, 404, 404, 404}},
		{artifactav1.Visibility_VISIBILITY_LINK, "", row{200, 401, 401, 401}},
		{artifactav1.Visibility_VISIBILITY_LINK, "stranger", row{200, 201, 403, 403}},
		{artifactav1.Visibility_VISIBILITY_INVITED, "viewer", row{200, 201, 200, 403}}, // started the thread
		{artifactav1.Visibility_VISIBILITY_INVITED, "owner", row{200, 201, 200, 200}},
	} {
		t.Run(fmt.Sprintf("%v/%s", c.vis, c.who), func(t *testing.T) {
			e := newThreadsEnv(t, artifactav1.Visibility_VISIBILITY_INVITED)
			id := e.start("viewer", `{"body":"x"}`).GetId()
			e.setVisibility(c.vis)
			for _, r := range []struct {
				method, path, body string
				want               int
			}{
				{"GET", "", "", c.want.read},
				{"POST", "", `{"body":"y"}`, c.want.write},
				{"POST", "/" + id + "/comments", `{"body":"y"}`, c.want.write},
				{"GET", "/wait?timeout=1&since=0:0", "", map[int]int{404: 404, 401: 401, 201: 200}[c.want.write]},
				{"POST", "/" + id + "/acknowledge", "", c.want.ack},
				{"POST", "/" + id + "/resolve", "", c.want.resolve},
				{"POST", "/" + id + "/reopen", "", c.want.resolve},
			} {
				code, body := e.do(c.who, r.method, e.path(r.path), r.body)
				if code != r.want {
					t.Errorf("%s %s: got %d, want %d (%s)", r.method, r.path, code, r.want, body)
				}
				if strings.Contains(body, "sub-of-") {
					t.Errorf("%s %s leaks a subject id: %s", r.method, r.path, body)
				}
				if code == 404 {
					if _, missing := e.do(c.who, r.method, strings.Replace(e.path(r.path), e.slug, "missing", 1), r.body); missing != body {
						t.Errorf("%s %s: hidden %q differs from missing %q", r.method, r.path, body, missing)
					}
				}
			}
		})
	}
}

func TestThreadBadRequests(t *testing.T) {
	e := newThreadsEnv(t, artifactav1.Visibility_VISIBILITY_INVITED)
	root := e.start("viewer", `{"body":"x"}`)
	other := newThreadsEnv(t, artifactav1.Visibility_VISIBILITY_INVITED)
	foreign := other.start("viewer", `{"body":"x"}`).GetId()
	_, out := e.do("owner", "POST", e.path("/"+root.GetId()+"/comments"), `{"body":"a reply"}`)
	v := &artifactav1.ThreadView{}
	_ = protojson.Unmarshal([]byte(out), v)
	replyID := v.GetComments()[1].GetId()

	for _, c := range []struct {
		method, path, body string
		want               int
	}{
		{"POST", "", `{"body":"  "}`, 400},
		{"POST", "", `{"body":"` + strings.Repeat("x", maxCommentRunes+1) + `"}`, 400},
		{"POST", "", `{"body":"` + strings.Repeat("x", maxThreadRequestBytes) + `"}`, 413},
		{"POST", "", `not json`, 400},
		{"POST", "", `{"body":"x","version":2}`, 400},
		{"POST", "", `{"body":"x","version":-1}`, 400},
		{"GET", "?status=maybe", "", 400},
		{"GET", "/wait?since=garbage", "", 400},
		{"GET", "/wait?timeout=0", "", 400},
		{"POST", "/nope/comments", `{"body":"x"}`, 404},
		{"POST", "/" + foreign + "/comments", `{"body":"x"}`, 404},
		{"POST", "/" + foreign + "/resolve", "", 404},
		{"POST", "/" + replyID + "/resolve", "", 404},
		{"POST", "/" + replyID + "/comments", `{"body":"x"}`, 404},
	} {
		if code, body := e.do("owner", c.method, e.path(c.path), c.body); code != c.want {
			t.Errorf("%s %s %.40s: got %d, want %d (%s)", c.method, c.path, c.body, code, c.want, body)
		}
	}
	if n := len(e.list("owner", "").GetThreads()); n != 1 {
		t.Errorf("a rejected request stored a thread: %d", n)
	}
}

// TestLegacyCommentsAreThreads: comments from before this release, and from the
// legacy routes, need no migration and wake a waiting client.
func TestLegacyCommentsAreThreads(t *testing.T) {
	e := newThreadsEnv(t, artifactav1.Visibility_VISIBILITY_INVITED)
	if err := e.srv.Store.AddComment(&artifactav1.Comment{Id: "old", Slug: e.slug, Version: 1, AuthorSub: "sub-of-viewer", AuthorEmail: "viewer@example.com", Body: "from 0.2", Resolved: true}); err != nil {
		t.Fatal(err)
	}
	l := e.list("viewer", "")
	if len(l.GetThreads()) != 1 || !l.GetThreads()[0].GetResolved() || l.GetThreads()[0].GetResolvedBy() != "" || !l.GetThreads()[0].GetCanResolve() {
		t.Fatalf("old comment as a thread: %v", l)
	}
	ch := e.wait("owner", "since="+l.GetCursor())
	if code, _ := e.do("viewer", "POST", "/artifacts/"+e.slug+"/comments", `{"body":"legacy","parent_id":"old"}`); code != 201 {
		t.Fatal(code)
	}
	if w := e.get(ch); len(w.resp.GetThreads()) != 1 || len(w.resp.GetThreads()[0].GetComments()) != 2 {
		t.Fatalf("wait after a legacy reply: %s", w.body)
	}
}

func TestWaitReturnsABurstTogether(t *testing.T) {
	e := newThreadsEnv(t, artifactav1.Visibility_VISIBILITY_INVITED)
	cur := e.list("owner", "").GetCursor()
	ch := e.wait("owner", "since="+cur)
	time.Sleep(30 * time.Millisecond)
	a := e.start("viewer", `{"body":"one"}`)
	b := e.start("viewer", `{"body":"two"}`)
	w := e.get(ch)
	if w.code != 200 || w.resp.GetTimedOut() || len(w.resp.GetThreads()) != 2 || w.resp.GetThreads()[0].GetId() != a.GetId() || w.resp.GetThreads()[1].GetId() != b.GetId() {
		t.Fatalf("burst: %s", w.body)
	}
	// Continuing from the returned cursor reports nothing twice.
	if w := e.get(e.wait("owner", "timeout=1&since="+w.resp.GetCursor())); !w.resp.GetTimedOut() || len(w.resp.GetThreads()) != 0 {
		t.Fatalf("after the burst: %s", w.body)
	}
}

// TestWaitExcludesOnlyTheCallersOwnAgent: two people may run the same tool.
func TestWaitExcludesOnlyTheCallersOwnAgent(t *testing.T) {
	e := newThreadsEnv(t, artifactav1.Visibility_VISIBILITY_INVITED)
	id := e.start("viewer", `{"body":"x"}`).GetId()
	cur := e.list("owner", "").GetCursor()
	reply := func(who, via string) {
		if code, out := e.do(who, "POST", e.path("/"+id+"/comments"), fmt.Sprintf(`{"body":"r","via":%q}`, via)); code != 201 {
			t.Fatal(out)
		}
	}
	reply("owner", "claude-code")
	w := e.get(e.wait("owner", "timeout=1&exclude_via=claude-code&since="+cur))
	if !w.resp.GetTimedOut() || w.resp.GetCursor() == cur {
		t.Fatalf("own agent must not wake, and the cursor must move past it: %s", w.body)
	}
	for _, c := range [][2]string{{"viewer", "claude-code"}, {"owner", ""}, {"owner", "other-tool"}} {
		reply(c[0], c[1])
		next := e.get(e.wait("owner", "timeout=5&exclude_via=claude-code&since="+w.resp.GetCursor()))
		if next.resp.GetTimedOut() || len(next.resp.GetThreads()) != 1 {
			t.Errorf("%v should wake: %s", c, next.body)
		}
		w = next
	}
}

func TestWaitEndsWhenAccessIsRemoved(t *testing.T) {
	e := newThreadsEnv(t, artifactav1.Visibility_VISIBILITY_INVITED)
	ch := e.wait("viewer", "since="+e.list("viewer", "").GetCursor())
	time.Sleep(30 * time.Millisecond)
	e.setVisibility(artifactav1.Visibility_VISIBILITY_PRIVATE)
	e.start("owner", `{"body":"secret"}`)
	if w := e.get(ch); w.code != 404 || strings.Contains(w.body, "secret") {
		t.Fatalf("got %d %s", w.code, w.body)
	}
}

func TestWaitResyncsOnAStaleCursor(t *testing.T) {
	e := newThreadsEnv(t, artifactav1.Visibility_VISIBILITY_INVITED)
	e.start("viewer", `{"body":"x"}`)
	w := e.get(e.wait("owner", "since=someotherepoch:7"))
	if !w.resp.GetResync() || w.resp.GetTimedOut() || w.resp.GetCursor() != e.list("owner", "").GetCursor() {
		t.Fatalf("got %s", w.body)
	}
}

func TestWaitEndsOnShutdownAndDisconnect(t *testing.T) {
	e := newThreadsEnv(t, artifactav1.Visibility_VISIBILITY_INVITED)
	draining := make(chan struct{})
	e.srv.Draining = draining
	ch := e.wait("owner", "")
	time.Sleep(30 * time.Millisecond)
	close(draining)
	if w := e.get(ch); w.code != 200 || !w.resp.GetTimedOut() || w.took > 2*time.Second {
		t.Fatalf("shutdown: %d after %v", w.code, w.took)
	}
	e.srv.Draining = nil

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		req := httptest.NewRequest("GET", e.path("/wait"), nil).WithContext(ctx)
		req.Header.Set("X-Test-Sub", "owner")
		e.h.ServeHTTP(httptest.NewRecorder(), req)
		close(done)
	}()
	time.Sleep(30 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("a wait outlived its client")
	}
	e.srv.waits.mu.Lock()
	defer e.srv.waits.mu.Unlock()
	if e.srv.waits.total != 0 || len(e.srv.waits.bySub) != 0 {
		t.Errorf("wait slots leaked: %d %v", e.srv.waits.total, e.srv.waits.bySub)
	}
}

func TestWaitLimits(t *testing.T) {
	var l waitLimiter
	var release []func()
	for range maxWaitsPerSub {
		r, _ := l.acquire("a")
		release = append(release, r)
	}
	if r, code := l.acquire("a"); r != nil || code != http.StatusTooManyRequests {
		t.Errorf("per person: %d", code)
	}
	if r, _ := l.acquire("b"); r == nil {
		t.Error("one person's waits must not block another's")
	}
	release[0]()
	if r, _ := l.acquire("a"); r == nil {
		t.Error("a released slot must be usable")
	}
	for i := 0; l.total < maxWaitsTotal; i++ {
		l.acquire(fmt.Sprint("u", i))
	}
	if r, code := l.acquire("new"); r != nil || code != http.StatusServiceUnavailable {
		t.Errorf("per process: %d", code)
	}
}

// TestThreadLimitIsPerPerson: behind an ingress everyone shares one IP.
func TestThreadLimitIsPerPerson(t *testing.T) {
	e := newThreadsEnv(t, artifactav1.Visibility_VISIBILITY_INVITED)
	for range threadsPerMinute {
		e.do("owner", "GET", e.path(""), "")
	}
	if code, _ := e.do("owner", "GET", e.path(""), ""); code != http.StatusTooManyRequests {
		t.Errorf("over the limit: got %d, want 429", code)
	}
	if code, _ := e.do("viewer", "GET", e.path(""), ""); code != http.StatusOK {
		t.Errorf("another person on the same IP: got %d, want 200", code)
	}
}

// TestPublishSkipsLeftoverBytes: a crash between writing bytes and recording the
// version leaves bytes behind. The next publish takes the number after them.
func TestPublishSkipsLeftoverBytes(t *testing.T) {
	e := newThreadsEnv(t, artifactav1.Visibility_VISIBILITY_INVITED)
	if err := e.srv.Blob.Put(e.slug, 2, strings.NewReader("leftover")); err != nil {
		t.Fatal(err)
	}
	code, out := e.do("owner", "POST", "/artifacts/"+e.slug+"/versions", "<h1>v3</h1>")
	if code != 201 || !strings.Contains(out, `"version":3`) {
		t.Fatalf("got %d %s", code, out)
	}
	if _, body := e.do("owner", "GET", "/a/"+e.slug+"/raw", ""); body != "<h1>v3</h1>" {
		t.Errorf("latest serves %q", body)
	}
}
