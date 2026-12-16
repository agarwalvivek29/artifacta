package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	artifactav1 "github.com/agarwalvivek29/here.now/packages/schema/generated/go/artifacta/v1"
	"github.com/agarwalvivek29/here.now/services/artifacta-api/internal/domain"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Threads v2 (spec 48, ADR-0032). Every route goes through viewableArtifact, so
// "cannot view" and "does not exist" are the same 404, and a thread id is only
// ever looked up within its own artifact.

const (
	maxThreadRequestBytes = 64 << 10
	// threadsPerMinute is counted per person: behind an ingress every client has
	// the same IP.
	threadsPerMinute = 300

	maxWait          = 50 * time.Second
	defaultWaitPoll  = time.Second
	defaultWaitBurst = 1500 * time.Millisecond
	maxWaitsPerSub   = 8
	maxWaitsTotal    = 256
)

// waitThreadsPath is left out of the latency and in-flight metrics: a request that
// is meant to take 50 s says nothing about how fast the server is.
const waitThreadsPath = "/artifacts/{slug}/threads/wait"

// ── creating comments (shared with the legacy routes) ───────────────────────

// newComment validates text and fills in a comment by who. The message returned
// is safe to show; empty means valid.
func newComment(slug string, version int32, who *artifactav1.Identity, text string) (*artifactav1.Comment, string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, "empty comment"
	}
	if utf8.RuneCountInString(text) > maxCommentRunes {
		return nil, "comment too long"
	}
	return &artifactav1.Comment{
		Id: domain.NewSlug(), Slug: slug, Version: version,
		AuthorSub: who.GetSub(), AuthorEmail: who.GetEmail(),
		CreatedAt: timestamppb.Now(), Body: text,
	}, ""
}

// cleanAnchor bounds a client's text anchor (ADR-0015). It is display metadata,
// never trusted for access. A missing or oversized quote gives nil, which makes
// the comment about the whole page instead of failing it.
func cleanAnchor(a *artifactav1.TextAnchor) *artifactav1.TextAnchor {
	q := strings.TrimSpace(a.GetQuote())
	if q == "" || utf8.RuneCountInString(q) > maxQuoteRunes {
		return nil
	}
	return &artifactav1.TextAnchor{
		Quote:  q,
		Prefix: clampRunes(a.GetPrefix(), maxAnchorContextRunes),
		Suffix: clampRunes(a.GetSuffix(), maxAnchorContextRunes),
		Start:  a.GetStart(),
		End:    a.GetEnd(),
	}
}

func threadEvent(slug, threadID, commentID string, typ artifactav1.ThreadEventType, who *artifactav1.Identity, via string) *artifactav1.ThreadEvent {
	return &artifactav1.ThreadEvent{
		Slug: slug, ThreadId: threadID, CommentId: commentID, Type: typ,
		ActorSub: who.GetSub(), Via: via, At: timestamppb.Now(),
	}
}

// recordComment stores c with its event. via is the cleaned tool label, or "".
func (s *Server) recordComment(c *artifactav1.Comment, who *artifactav1.Identity, via string) error {
	var meta *artifactav1.CommentMeta
	if via != "" {
		meta = &artifactav1.CommentMeta{CommentId: c.GetId(), Slug: c.GetSlug(), Via: via}
	}
	thread, typ := c.GetId(), artifactav1.ThreadEventType_THREAD_EVENT_TYPE_CREATED
	if c.GetParentId() != "" {
		thread, typ = c.GetParentId(), artifactav1.ThreadEventType_THREAD_EVENT_TYPE_REPLIED
	}
	return s.Store.RecordComment(c, meta, threadEvent(c.GetSlug(), thread, c.GetId(), typ, who, via))
}

// resolveThread marks a thread resolved. false = no such thread.
func (s *Server) resolveThread(slug, id string, who *artifactav1.Identity, via string) (bool, error) {
	ev := threadEvent(slug, id, "", artifactav1.ThreadEventType_THREAD_EVENT_TYPE_RESOLVED, who, via)
	return s.Store.UpdateThread(slug, id, ev, func(root *artifactav1.Comment, t *artifactav1.Thread) error {
		if root.GetResolved() {
			return domain.ErrNoChange
		}
		root.Resolved = true
		t.ResolvedBySub, t.ResolvedByEmail, t.ResolvedAt = who.GetSub(), who.GetEmail(), timestamppb.Now()
		return nil
	})
}

// ── handlers ────────────────────────────────────────────────────────────────

// signedInViewer is viewableArtifact for routes that need a person. Someone who
// can view a LINK artifact without signing in gets 401; everyone who cannot view
// it gets the same 404 as for a missing one.
func (s *Server) signedInViewer(w http.ResponseWriter, r *http.Request, slug string) (*artifactav1.Artifact, *artifactav1.Identity, bool) {
	art, who, ok := s.viewableArtifact(w, r, slug)
	if !ok {
		return nil, nil, false
	}
	if who.GetSub() == "" {
		http.Error(w, "sign in to comment", http.StatusUnauthorized)
		return nil, nil, false
	}
	return art, who, true
}

// listThreads is GET /artifacts/{slug}/threads[?status=open|resolved].
func (s *Server) listThreads(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	art, who, ok := s.viewableArtifact(w, r, slug)
	if !ok {
		return
	}
	status := r.URL.Query().Get("status")
	if status != "" && status != "open" && status != "resolved" {
		http.Error(w, "unknown status (want open or resolved)", http.StatusBadRequest)
		return
	}
	// The cursor is read first. A comment written in between is then both in the
	// list and reported again by a wait, which is harmless; the other order could
	// miss it.
	cur, err := s.Store.LatestEventCursor(slug)
	if err != nil {
		http.Error(w, "unavailable", http.StatusInternalServerError)
		return
	}
	threads, err := s.threadViews(art, who, func(v *artifactav1.ThreadView) bool {
		return status == "" || v.GetResolved() == (status == "resolved")
	})
	if err != nil {
		http.Error(w, "unavailable", http.StatusInternalServerError)
		return
	}
	writeProtoJSON(w, &artifactav1.ListThreadsResponse{
		Threads: threads, Cursor: cur.String(), LatestVersion: art.GetLatestVersion(),
	})
}

// createThread is POST /artifacts/{slug}/threads.
func (s *Server) createThread(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	art, who, ok := s.signedInViewer(w, r, slug)
	if !ok {
		return
	}
	req := &artifactav1.CreateThreadRequest{}
	if !readProtoJSON(w, r, req) {
		return
	}
	version := req.GetVersion()
	if version == 0 {
		version = art.GetLatestVersion()
	}
	if version < 1 || version > art.GetLatestVersion() {
		http.Error(w, "no such version", http.StatusBadRequest)
		return
	}
	c, problem := newComment(slug, version, who, req.GetBody())
	if problem != "" {
		http.Error(w, problem, http.StatusBadRequest)
		return
	}
	c.Anchor = cleanAnchor(req.GetAnchor())
	if err := s.recordComment(c, who, domain.CleanVia(req.GetVia())); err != nil {
		http.Error(w, "unavailable", http.StatusInternalServerError)
		return
	}
	s.writeThread(w, art, who, c.GetId(), http.StatusCreated)
}

// replyToThread is POST /artifacts/{slug}/threads/{id}/comments.
func (s *Server) replyToThread(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	art, who, ok := s.signedInViewer(w, r, slug)
	if !ok {
		return
	}
	root, ok := s.rootComment(slug, r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	req := &artifactav1.ReplyToThreadRequest{}
	if !readProtoJSON(w, r, req) {
		return
	}
	c, problem := newComment(slug, root.GetVersion(), who, req.GetBody())
	if problem != "" {
		http.Error(w, problem, http.StatusBadRequest)
		return
	}
	c.ParentId = root.GetId()
	if err := s.recordComment(c, who, domain.CleanVia(req.GetVia())); err != nil {
		http.Error(w, "unavailable", http.StatusInternalServerError)
		return
	}
	s.writeThread(w, art, who, root.GetId(), http.StatusCreated)
}

// threadAction is POST /artifacts/{slug}/threads/{id}/{resolve|reopen|acknowledge}.
// Each is idempotent: repeating one changes nothing and records no event.
func (s *Server) threadAction(typ artifactav1.ThreadEventType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		slug, id := r.PathValue("slug"), r.PathValue("id")
		art, who, ok := s.signedInViewer(w, r, slug)
		if !ok {
			return
		}
		root, ok := s.rootComment(slug, id)
		if !ok {
			http.NotFound(w, r)
			return
		}
		isOwner := who.GetSub() == art.GetOwnerSub()
		if typ == artifactav1.ThreadEventType_THREAD_EVENT_TYPE_ACKNOWLEDGED {
			if !isOwner {
				http.Error(w, "only the owner can acknowledge", http.StatusForbidden)
				return
			}
		} else if !domain.CanResolve(art, root, who) {
			http.Error(w, "only the owner or the person who started the thread can do this", http.StatusForbidden)
			return
		}
		req := &artifactav1.ThreadActionRequest{}
		if !readProtoJSON(w, r, req) {
			return
		}
		via := domain.CleanVia(req.GetVia())

		var found bool
		var err error
		switch typ {
		case artifactav1.ThreadEventType_THREAD_EVENT_TYPE_RESOLVED:
			found, err = s.resolveThread(slug, id, who, via)
		case artifactav1.ThreadEventType_THREAD_EVENT_TYPE_REOPENED:
			found, err = s.Store.UpdateThread(slug, id, threadEvent(slug, id, "", typ, who, via),
				func(root *artifactav1.Comment, t *artifactav1.Thread) error {
					if !root.GetResolved() {
						return domain.ErrNoChange
					}
					root.Resolved = false
					// Both "resolved by" and "working on it" are over.
					proto.Reset(t)
					t.Id, t.Slug = id, slug
					return nil
				})
		default:
			found, err = s.Store.UpdateThread(slug, id, threadEvent(slug, id, "", typ, who, via),
				func(root *artifactav1.Comment, t *artifactav1.Thread) error {
					if root.GetResolved() || t.GetAcknowledgedAt() != nil {
						return domain.ErrNoChange
					}
					t.AcknowledgedBySub, t.AcknowledgedByEmail = who.GetSub(), who.GetEmail()
					t.AcknowledgedVia, t.AcknowledgedAt = via, timestamppb.Now()
					return nil
				})
		}
		if err != nil {
			http.Error(w, "unavailable", http.StatusInternalServerError)
			return
		}
		if !found {
			http.NotFound(w, r)
			return
		}
		s.writeThread(w, art, who, id, http.StatusOK)
	}
}

// waitThreads is GET /artifacts/{slug}/threads/wait: it answers when something
// changes after ?since=, or after ?timeout= seconds (at most 50). The store is
// polled, so it works with any number of replicas. After the first change it
// waits a moment longer, so a burst of comments arrives together.
func (s *Server) waitThreads(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	_, who, ok := s.signedInViewer(w, r, slug)
	if !ok {
		return
	}
	q := r.URL.Query()
	timeout := maxWait
	if raw := q.Get("timeout"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			http.Error(w, "bad timeout (want seconds, 1 to 50)", http.StatusBadRequest)
			return
		}
		timeout = min(time.Duration(n)*time.Second, maxWait)
	}
	var cur domain.EventCursor
	var err error
	if raw := q.Get("since"); raw != "" {
		if cur, err = domain.ParseEventCursor(raw); err != nil {
			http.Error(w, "bad cursor", http.StatusBadRequest)
			return
		}
	} else if cur, err = s.Store.LatestEventCursor(slug); err != nil {
		http.Error(w, "unavailable", http.StatusInternalServerError)
		return
	}
	excludeVia := domain.CleanVia(q.Get("exclude_via"))

	release, status := s.waits.acquire(who.GetSub())
	if release == nil {
		w.Header().Set("Retry-After", "10")
		http.Error(w, "too many waiting requests", status)
		return
	}
	defer release()
	s.Metrics.waiting(1)
	defer s.Metrics.waiting(-1)

	resp := &artifactav1.WaitThreadsResponse{}
	changed := map[string]bool{}
	if !s.pollEvents(r.Context(), slug, &cur, timeout, resp, func(ev *artifactav1.ThreadEvent) {
		// Skip the caller's own agent, not other people who use the same tool.
		if excludeVia != "" && ev.GetVia() == excludeVia && ev.GetActorSub() == who.GetSub() {
			return
		}
		changed[ev.GetThreadId()] = true
	}, func() bool { return len(changed) > 0 }) {
		if r.Context().Err() == nil {
			http.Error(w, "unavailable", http.StatusInternalServerError)
		}
		return
	}

	// Access may have been removed during the wait.
	art, who, ok := s.signedInViewer(w, r, slug)
	if !ok {
		return
	}
	if len(changed) > 0 {
		if resp.Threads, err = s.threadViews(art, who, func(v *artifactav1.ThreadView) bool { return changed[v.GetId()] }); err != nil {
			http.Error(w, "unavailable", http.StatusInternalServerError)
			return
		}
	}
	resp.Cursor, resp.LatestVersion = cur.String(), art.GetLatestVersion()
	resp.TimedOut = len(changed) == 0 && !resp.Resync
	writeProtoJSON(w, resp)
}

// pollEvents feeds new events to on, moving cur past them, until the burst after
// the first wanted event is over, the timeout passes, or the server is draining.
// It sets resp.Resync when cur cannot be continued. false = the client left or the
// store failed.
func (s *Server) pollEvents(ctx context.Context, slug string, cur *domain.EventCursor, timeout time.Duration,
	resp *artifactav1.WaitThreadsResponse, on func(*artifactav1.ThreadEvent), wanted func() bool) bool {
	poll, burst := s.waitPoll, s.waitBurst
	if poll == 0 {
		poll, burst = defaultWaitPoll, defaultWaitBurst
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	tick := time.NewTicker(poll)
	defer tick.Stop()
	var burstOver <-chan time.Time
	for {
		evs, ok, err := s.Store.EventsSince(slug, *cur)
		if err != nil {
			return false
		}
		if !ok {
			resp.Resync = true
			*cur, err = s.Store.LatestEventCursor(slug)
			return err == nil
		}
		for _, ev := range evs {
			*cur = domain.EventCursor{Epoch: ev.GetEpoch(), Seq: ev.GetSeq()}
			on(ev)
		}
		if burstOver == nil && wanted() {
			burstOver = time.After(burst)
		}
		select {
		case <-ctx.Done():
			return false
		case <-s.Draining:
			return true
		case <-deadline.C:
			return true
		case <-burstOver:
			return true
		case <-tick.C:
		}
	}
}

// waitLimiter caps waiting requests per person and per process. The zero value
// is ready to use.
type waitLimiter struct {
	mu    sync.Mutex
	total int
	bySub map[string]int
}

// acquire returns a release func, or nil and the status to answer with.
func (l *waitLimiter) acquire(sub string) (func(), int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.total >= maxWaitsTotal {
		return nil, http.StatusServiceUnavailable
	}
	if l.bySub[sub] >= maxWaitsPerSub {
		return nil, http.StatusTooManyRequests
	}
	if l.bySub == nil {
		l.bySub = map[string]int{}
	}
	l.total++
	l.bySub[sub]++
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.total--
		if l.bySub[sub]--; l.bySub[sub] == 0 {
			delete(l.bySub, sub)
		}
	}, 0
}

// ── views ───────────────────────────────────────────────────────────────────

// threadViews builds what who may see of art's threads, oldest first, keeping
// those that match. Subject ids never leave the server.
func (s *Server) threadViews(art *artifactav1.Artifact, who *artifactav1.Identity, keep func(*artifactav1.ThreadView) bool) ([]*artifactav1.ThreadView, error) {
	slug := art.GetSlug()
	comments, err := s.Store.Comments(slug) // oldest first
	if err != nil {
		return nil, err
	}
	threads, err := s.Store.Threads(slug)
	if err != nil {
		return nil, err
	}
	metas, err := s.Store.CommentMetas(slug)
	if err != nil {
		return nil, err
	}
	facts := make(map[string]*artifactav1.Thread, len(threads))
	for _, t := range threads {
		facts[t.GetId()] = t
	}
	via := make(map[string]string, len(metas))
	for _, m := range metas {
		via[m.GetCommentId()] = m.GetVia()
	}

	views := map[string]*artifactav1.ThreadView{}
	var out []*artifactav1.ThreadView
	for _, c := range comments {
		if c.GetParentId() != "" {
			continue
		}
		v := &artifactav1.ThreadView{
			Id: c.GetId(), Version: c.GetVersion(), Anchor: c.GetAnchor(),
			Resolved: c.GetResolved(), CanResolve: domain.CanResolve(art, c, who),
		}
		t := facts[c.GetId()]
		if c.GetResolved() {
			v.ResolvedBy, v.ResolvedAt = t.GetResolvedByEmail(), t.GetResolvedAt()
		}
		v.AcknowledgedBy, v.AcknowledgedVia, v.AcknowledgedAt = t.GetAcknowledgedByEmail(), t.GetAcknowledgedVia(), t.GetAcknowledgedAt()
		views[c.GetId()] = v
		out = append(out, v)
	}
	for _, c := range comments {
		id := c.GetId()
		if c.GetParentId() != "" {
			id = c.GetParentId()
		}
		v := views[id]
		if v == nil {
			continue // a reply whose thread is gone
		}
		v.Comments = append(v.Comments, &artifactav1.CommentView{
			Id: c.GetId(), AuthorEmail: c.GetAuthorEmail(), Via: via[c.GetId()], Body: c.GetBody(),
			CreatedAt: c.GetCreatedAt(), IsMe: who.GetSub() != "" && who.GetSub() == c.GetAuthorSub(),
		})
		v.LastActivityAt = c.GetCreatedAt()
	}
	kept := out[:0]
	for _, v := range out {
		// The first comment starts the thread, even if clocks on two replicas put
		// a reply before it.
		sort.SliceStable(v.Comments, func(i, j int) bool {
			return v.Comments[i].GetId() == v.GetId() && v.Comments[j].GetId() != v.GetId()
		})
		if keep(v) {
			kept = append(kept, v)
		}
	}
	return kept, nil
}

func (s *Server) writeThread(w http.ResponseWriter, art *artifactav1.Artifact, who *artifactav1.Identity, id string, status int) {
	views, err := s.threadViews(art, who, func(v *artifactav1.ThreadView) bool { return v.GetId() == id })
	if err != nil || len(views) != 1 {
		http.Error(w, "unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	writeProtoJSON(w, views[0])
}

// readProtoJSON decodes the request body into m; an empty body leaves m empty. It
// answers 400 or 413 itself and returns false on a bad body.
func readProtoJSON(w http.ResponseWriter, r *http.Request, m proto.Message) bool {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxThreadRequestBytes))
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
			return false
		}
		http.Error(w, "bad request", http.StatusBadRequest)
		return false
	}
	if len(b) == 0 {
		return true
	}
	if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(b, m); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return false
	}
	return true
}

// limitPerPerson is rateLimit keyed by the signed-in person, or by IP for someone
// who is not signed in.
func (s *Server) limitPerPerson(next http.HandlerFunc) http.Handler {
	rl := &rateLimiter{perMinute: threadsPerMinute, windows: make(map[string]*window)}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := "ip:" + clientIP(r.RemoteAddr)
		if who, ok := s.Auth.Identify(r); ok && who.GetSub() != "" {
			key = "sub:" + who.GetSub()
		}
		if !rl.allow(key, time.Now()) {
			w.Header().Set("Retry-After", "60")
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		next(w, r)
	})
}
