package infra_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	artifactav1 "github.com/agarwalvivek29/here.now/packages/schema/generated/go/artifacta/v1"
	"github.com/agarwalvivek29/here.now/services/artifacta-api/internal/api"
	"github.com/agarwalvivek29/here.now/services/artifacta-api/internal/domain"
	"github.com/agarwalvivek29/here.now/services/artifacta-api/internal/infra"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// The metadata store has two interchangeable backends (file, postgres). This
// suite runs the identical behaviour checks against whichever store is passed,
// so "works consistently on both" is verified, not asserted. It uses a unique
// per-run key prefix and only relative assertions, so it is safe to re-run
// against a non-empty database.
func runStoreConformance(t *testing.T, st api.Store) {
	t.Helper()
	k := fmt.Sprintf("t%d", time.Now().UnixNano()) // unique prefix for this run
	slug := k + "art"
	owner := k + "owner"

	// PutArtifact / GetArtifact roundtrip.
	art := &artifactav1.Artifact{
		Slug: slug, OwnerSub: owner, Title: "Q3", Visibility: artifactav1.Visibility_VISIBILITY_PRIVATE,
		ContentType: "text/html", LatestVersion: 1, CreatedAt: timestamppb.Now(),
	}
	if err := st.PutArtifact(art); err != nil {
		t.Fatalf("PutArtifact: %v", err)
	}
	got, ok, err := st.GetArtifact(slug)
	if err != nil || !ok {
		t.Fatalf("GetArtifact: ok=%v err=%v", ok, err)
	}
	if got.GetOwnerSub() != owner || got.GetTitle() != "Q3" || got.GetLatestVersion() != 1 {
		t.Fatalf("roundtrip mismatch: %+v", got)
	}
	if _, ok, _ := st.GetArtifact(k + "nope"); ok {
		t.Fatal("GetArtifact of unknown slug returned ok")
	}

	// Listings include our artifact.
	owned, err := st.ListByOwner(owner)
	if err != nil {
		t.Fatal(err)
	}
	if !containsSlug(owned, slug) {
		t.Fatal("ListByOwner missing artifact")
	}

	// Labels: claim, uniqueness, idempotency, release, lookup.
	label := k + "lbl"
	if okc, err := st.SetLabel(slug, label); err != nil || !okc {
		t.Fatalf("SetLabel claim = %v,%v want true", okc, err)
	}
	if got, ok, _ := st.SlugForLabel(label); !ok || got != slug {
		t.Fatalf("SlugForLabel = %q,%v want %s,true", got, ok, slug)
	}
	if okc, _ := st.SetLabel(slug, label); !okc {
		t.Fatal("re-claim same label by same slug should be idempotent true")
	}
	// A second artifact cannot take the label.
	slug2 := k + "art2"
	if err := st.PutArtifact(&artifactav1.Artifact{Slug: slug2, OwnerSub: owner, LatestVersion: 1, CreatedAt: timestamppb.Now()}); err != nil {
		t.Fatal(err)
	}
	if okc, err := st.SetLabel(slug2, label); err != nil || okc {
		t.Fatalf("SetLabel of taken label = %v,%v want false (no double-assign)", okc, err)
	}
	// Renaming releases the old label.
	if okc, _ := st.SetLabel(slug, label+"2"); !okc {
		t.Fatal("rename claim failed")
	}
	if _, ok, _ := st.SlugForLabel(label); ok {
		t.Fatal("old label still resolves after rename")
	}
	if okc, _ := st.SetLabel(k+"ghost", label); okc {
		t.Fatal("SetLabel on unknown slug returned true")
	}

	// Grants: add by email, list, remove by email; add by sub, remove by sub.
	if err := st.AddGrant(&artifactav1.Grant{Slug: slug, GranteeEmail: "sam@x.co", CreatedAt: timestamppb.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddGrant(&artifactav1.Grant{Slug: slug, GranteeSub: owner + "b", CreatedAt: timestamppb.Now()}); err != nil {
		t.Fatal(err)
	}
	g, err := st.Grants(slug)
	if err != nil {
		t.Fatal(err)
	}
	if len(g) != 2 {
		t.Fatalf("Grants = %d want 2", len(g))
	}
	if removed, err := st.RemoveGrant(slug, "SAM@x.co"); err != nil || !removed { // case-insensitive email
		t.Fatalf("RemoveGrant email = %v,%v want true", removed, err)
	}
	if removed, _ := st.RemoveGrant(slug, "nobody@x.co"); removed {
		t.Fatal("RemoveGrant of unknown returned true")
	}
	if g, err := st.Grants(slug); err != nil || len(g) != 1 {
		t.Fatalf("after remove Grants = %d (err %v) want 1", len(g), err)
	}
	// ListByGrantee is subject-based.
	shared, err := st.ListByGrantee(owner + "b")
	if err != nil {
		t.Fatal(err)
	}
	if !containsSlug(shared, slug) {
		t.Fatal("ListByGrantee missing artifact for granted subject")
	}

	// ListByVisibility backs the dashboard's Org tab. Use two dedicated artifacts —
	// one ORG, one explicitly PRIVATE — with relative assertions so this holds on a
	// shared, non-empty store: each visibility's listing must include its own
	// artifact and exclude the other's (visibility is the filter, and it is exact —
	// e.g. the PRIVATE listing must not sweep in the ORG one).
	slugOrg, slugPriv := k+"org", k+"priv"
	if err := st.PutArtifact(&artifactav1.Artifact{
		Slug: slugOrg, OwnerSub: owner, Visibility: artifactav1.Visibility_VISIBILITY_ORG,
		LatestVersion: 1, CreatedAt: timestamppb.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutArtifact(&artifactav1.Artifact{
		Slug: slugPriv, OwnerSub: owner, Visibility: artifactav1.Visibility_VISIBILITY_PRIVATE,
		LatestVersion: 1, CreatedAt: timestamppb.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	orgList, err := st.ListByVisibility(artifactav1.Visibility_VISIBILITY_ORG)
	if err != nil {
		t.Fatal(err)
	}
	if !containsSlug(orgList, slugOrg) {
		t.Fatal("ListByVisibility(ORG) missing the ORG artifact")
	}
	if containsSlug(orgList, slugPriv) {
		t.Fatal("ListByVisibility(ORG) leaked a PRIVATE artifact")
	}
	privList, err := st.ListByVisibility(artifactav1.Visibility_VISIBILITY_PRIVATE)
	if err != nil {
		t.Fatal(err)
	}
	if !containsSlug(privList, slugPriv) {
		t.Fatal("ListByVisibility(PRIVATE) missing the PRIVATE artifact")
	}
	if containsSlug(privList, slugOrg) {
		t.Fatal("ListByVisibility(PRIVATE) leaked an ORG artifact")
	}

	// AllArtifacts (ADR-0026): the full, unscoped enumeration migration drives from.
	// Relative assertion (contains our three) so it holds on a shared, non-empty store.
	all, err := st.AllArtifacts()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{slug, slugOrg, slugPriv} {
		if !containsSlug(all, want) {
			t.Fatalf("AllArtifacts missing %s", want)
		}
	}

	// Search (ADR-0025): identical behaviour on both backends. Uses a unique token
	// so assertions are absolute even on a shared, non-empty store. Covers the text
	// filter, owner_email match, owner-scoped grantee match (the leak defense),
	// visibility filter, and pagination.
	tok := k + "srch"
	searcher := k + "searcher"
	for i, name := range []string{"a", "b", "c"} {
		if err := st.PutArtifact(&artifactav1.Artifact{
			Slug: tok + name, OwnerSub: searcher, OwnerEmail: searcher + "@x.co",
			Title: tok + " " + name, Visibility: artifactav1.Visibility_VISIBILITY_PRIVATE,
			LatestVersion: 1, CreatedAt: timestamppb.New(time.Unix(int64(1_700_000_000+i), 0)),
		}); err != nil {
			t.Fatal(err)
		}
	}
	// A grantee on the searcher's OWN artifact (matchable) and a foreign org
	// artifact with a grantee bearing the same token (must NOT be matchable).
	if err := st.AddGrant(&artifactav1.Grant{Slug: tok + "a", GranteeEmail: tok + "own@x.co"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutArtifact(&artifactav1.Artifact{
		Slug: tok + "foreign", OwnerSub: k + "stranger", OwnerEmail: k + "stranger@x.co",
		Title: "unrelated", Visibility: artifactav1.Visibility_VISIBILITY_ORG,
		LatestVersion: 1, CreatedAt: timestamppb.New(time.Unix(1_700_000_009, 0)),
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddGrant(&artifactav1.Grant{Slug: tok + "foreign", GranteeEmail: tok + "foreign@x.co"}); err != nil {
		t.Fatal(err)
	}

	mkQ := func(text, email string) domain.SearchQuery {
		q := domain.SearchQuery{ViewerSub: searcher, ViewerEmail: searcher + "@x.co", Text: text, Email: email}
		q.Normalize()
		return q
	}
	// Text filter: the three token artifacts (searcher owns them, so they are visible).
	if items, total, err := st.SearchArtifacts(mkQ(tok+" ", "")); err != nil || total != 3 || len(items) != 3 {
		t.Fatalf("SearchArtifacts text = %d items/%d total (err %v), want 3/3", len(items), total, err)
	}
	// owner_email match (unique prefix → exactly the searcher's three).
	if _, total, err := st.SearchArtifacts(mkQ("", searcher+"@x.co")); err != nil || total != 3 {
		t.Fatalf("SearchArtifacts owner_email total = %d (err %v), want 3", total, err)
	}
	// grantee_email on the searcher's OWN artifact matches exactly one.
	if items, total, err := st.SearchArtifacts(mkQ("", tok+"own@x.co")); err != nil || total != 1 || items[0].GetSlug() != tok+"a" {
		t.Fatalf("SearchArtifacts own grantee = %v/%d (err %v), want [%sa]/1", func() []string {
			var s []string
			for _, a := range items {
				s = append(s, a.GetSlug())
			}
			return s
		}(), total, err, tok)
	}
	// CRITICAL: a foreign org artifact's grantee email must NOT be matchable even
	// though the searcher can see the artifact (grant-list leak defense, ADR-0025).
	if _, total, err := st.SearchArtifacts(mkQ("", tok+"foreign@x.co")); err != nil || total != 0 {
		t.Fatalf("SearchArtifacts foreign grantee total = %d (err %v), want 0 (no leak)", total, err)
	}
	// Pagination: token text, page_size 2 → page 1 has 2, page 2 has 1, total 3 both.
	q1 := mkQ(tok+" ", "")
	q1.PageSize = 2
	q1.Page = 1
	if items, total, err := st.SearchArtifacts(q1); err != nil || total != 3 || len(items) != 2 {
		t.Fatalf("SearchArtifacts page1 = %d items/%d total (err %v), want 2/3", len(items), total, err)
	}
	q2 := q1
	q2.Page = 2
	if items, total, err := st.SearchArtifacts(q2); err != nil || total != 3 || len(items) != 1 {
		t.Fatalf("SearchArtifacts page2 = %d items/%d total (err %v), want 1/3", len(items), total, err)
	}

	// Versions: append + ordered list + get.
	for _, n := range []int32{1, 2, 3} {
		if err := st.AddVersion(&artifactav1.ArtifactVersion{Slug: slug, N: n, ContentType: "text/html", CreatedAt: timestamppb.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	vs, err := st.Versions(slug)
	if err != nil || len(vs) != 3 || vs[0].GetN() != 1 || vs[2].GetN() != 3 {
		t.Fatalf("Versions = %v (err %v), want [1 2 3]", vs, err)
	}
	if v, ok, _ := st.GetVersion(slug, 2); !ok || v.GetN() != 2 {
		t.Fatal("GetVersion(2) failed")
	}
	if _, ok, _ := st.GetVersion(slug, 99); ok {
		t.Fatal("GetVersion(99) returned ok")
	}

	// Comments: add + list + resolve.
	cid := k + "c1"
	if err := st.AddComment(&artifactav1.Comment{Id: cid, Slug: slug, Version: 1, Body: "hi", CreatedAt: timestamppb.Now()}); err != nil {
		t.Fatal(err)
	}
	cs, err := st.Comments(slug)
	if err != nil || len(cs) != 1 || cs[0].GetBody() != "hi" || cs[0].GetResolved() {
		t.Fatalf("Comments = %v (err %v)", cs, err)
	}
	if found, err := st.UpdateThread(slug, cid, &artifactav1.ThreadEvent{Slug: slug}, func(root *artifactav1.Comment, _ *artifactav1.Thread) error {
		root.Resolved = true
		return nil
	}); err != nil || !found {
		t.Fatalf("UpdateThread = %v,%v want true", found, err)
	}
	cs, _ = st.Comments(slug)
	if !cs[0].GetResolved() {
		t.Fatal("comment not resolved after UpdateThread")
	}

	// Audit hash chain: seq increments by 1 and prev_hash links (relative, so it
	// holds even on a non-empty store).
	e1 := &artifactav1.AuditEvent{Ts: timestamppb.Now(), Slug: slug, Action: artifactav1.AuditAction_AUDIT_ACTION_PUBLISH, Allowed: true}
	if err := st.Append(e1); err != nil {
		t.Fatal(err)
	}
	e2 := &artifactav1.AuditEvent{Ts: timestamppb.Now(), Slug: slug, Action: artifactav1.AuditAction_AUDIT_ACTION_VIEW, Allowed: true}
	if err := st.Append(e2); err != nil {
		t.Fatal(err)
	}
	if e2.GetSeq() != e1.GetSeq()+1 {
		t.Fatalf("audit seq did not increment: %d then %d", e1.GetSeq(), e2.GetSeq())
	}
	if e2.GetPrevHash() != e1.GetHash() || e2.GetHash() == "" {
		t.Fatal("audit chain not linked")
	}
	// AuditEvents + VerifyChain must agree the persisted chain is intact (this is
	// what `artifacta audit verify` runs, on either backend).
	events, err := st.AuditEvents()
	if err != nil {
		t.Fatalf("AuditEvents: %v", err)
	}
	if n, err := infra.VerifyChain(events); err != nil {
		t.Fatalf("VerifyChain over %d events: %v", n, err)
	}
}

// runAppendRawConformance verifies the verbatim, resumable audit-insert path
// (ADR-0026) on either backend. It uses a unique, high seq so it never collides with
// the contiguous seqs the rest of the suite writes via Append — safe on a shared DB.
func runAppendRawConformance(t *testing.T, st api.Store) {
	t.Helper()
	seq := time.Now().UnixNano() // unique + far above any Append-assigned seq
	ev := &artifactav1.AuditEvent{
		Seq: seq, PrevHash: "SENTINEL_PREV", Hash: "SENTINEL_HASH",
		Ts: timestamppb.Now(), Slug: "raw", Action: artifactav1.AuditAction_AUDIT_ACTION_VIEW, Allowed: true,
	}
	if err := st.AppendRaw(ev); err != nil {
		t.Fatalf("AppendRaw: %v", err)
	}
	// Verbatim: the stored row keeps the source seq/prev_hash/hash exactly (Append
	// would have overwritten them with computed values).
	events, err := st.AuditEvents()
	if err != nil {
		t.Fatal(err)
	}
	var got *artifactav1.AuditEvent
	for _, e := range events {
		if e.GetSeq() == seq {
			got = e
			break
		}
	}
	if got == nil {
		t.Fatalf("AppendRaw event seq %d not found", seq)
	}
	if got.GetHash() != "SENTINEL_HASH" || got.GetPrevHash() != "SENTINEL_PREV" {
		t.Fatalf("AppendRaw did not preserve verbatim: hash=%q prev=%q", got.GetHash(), got.GetPrevHash())
	}
	// Idempotent resume: same seq + identical hash is a no-op.
	if err := st.AppendRaw(ev); err != nil {
		t.Fatalf("AppendRaw re-insert (identical) should be a no-op, got: %v", err)
	}
	// Divergence: same seq + different hash is refused (never overwritten).
	diverged := &artifactav1.AuditEvent{
		Seq: seq, PrevHash: "SENTINEL_PREV", Hash: "DIFFERENT_HASH",
		Ts: timestamppb.Now(), Slug: "raw", Action: artifactav1.AuditAction_AUDIT_ACTION_VIEW, Allowed: true,
	}
	if err := st.AppendRaw(diverged); err == nil {
		t.Fatal("AppendRaw of a divergent hash at the same seq should error, got nil")
	}
}

// runLockConformance checks WithArtifactLock: one holder per artifact, Store calls
// allowed inside, other artifacts unaffected, and released after an error.
func runLockConformance(t *testing.T, st api.Store) {
	t.Helper()
	slug := "lock-" + domain.NewSlug()
	if err := st.PutArtifact(&artifactav1.Artifact{Slug: slug, OwnerSub: "o", LatestVersion: 0, CreatedAt: timestamppb.Now()}); err != nil {
		t.Fatal(err)
	}
	const n = 20
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := st.WithArtifactLock(slug, func() error {
				a, _, err := st.GetArtifact(slug)
				if err != nil {
					return err
				}
				a.LatestVersion++
				return st.PutArtifact(a)
			})
			if err != nil {
				t.Errorf("WithArtifactLock: %v", err)
			}
		}()
	}
	wg.Wait()
	if a, _, _ := st.GetArtifact(slug); a.GetLatestVersion() != n {
		t.Errorf("lost updates under the lock: got %d, want %d", a.GetLatestVersion(), n)
	}

	boom := errors.New("boom")
	if err := st.WithArtifactLock(slug, func() error { return boom }); !errors.Is(err, boom) {
		t.Errorf("fn's error must be returned, got %v", err)
	}
	// Holding one artifact's lock must not block another's, and an error above
	// must have released this one.
	err := st.WithArtifactLock(slug, func() error {
		done := make(chan error, 1)
		go func() { done <- st.WithArtifactLock("other-"+slug, func() error { return nil }) }()
		select {
		case err := <-done:
			return err
		case <-time.After(5 * time.Second):
			return errors.New("another artifact's lock was blocked")
		}
	})
	if err != nil {
		t.Errorf("independent locks: %v", err)
	}
}

// runThreadConformance checks threads v2 storage (ADR-0032) on both backends.
func runThreadConformance(t *testing.T, st api.Store) {
	t.Helper()
	slug := "thr-" + domain.NewSlug()
	root := &artifactav1.Comment{Id: "r-" + domain.NewSlug(), Slug: slug, Version: 1, AuthorSub: "a", Body: "root", CreatedAt: timestamppb.Now()}
	reply := &artifactav1.Comment{Id: "p-" + domain.NewSlug(), Slug: slug, Version: 1, AuthorSub: "b", Body: "reply", ParentId: root.GetId(), CreatedAt: timestamppb.Now()}
	ev := func(typ artifactav1.ThreadEventType) *artifactav1.ThreadEvent {
		return &artifactav1.ThreadEvent{Slug: slug, ThreadId: root.GetId(), Type: typ, ActorSub: "a", At: timestamppb.Now()}
	}
	start, err := st.LatestEventCursor(slug)
	if err != nil || start.String() != "0:0" {
		t.Fatalf("cursor before any event: %q %v", start, err)
	}
	if err := st.RecordComment(root, nil, ev(artifactav1.ThreadEventType_THREAD_EVENT_TYPE_CREATED)); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordComment(reply, &artifactav1.CommentMeta{CommentId: reply.GetId(), Slug: slug, Via: "bot"}, ev(artifactav1.ThreadEventType_THREAD_EVENT_TYPE_REPLIED)); err != nil {
		t.Fatal(err)
	}
	if ms, _ := st.CommentMetas(slug); len(ms) != 1 || ms[0].GetVia() != "bot" || ms[0].GetCommentId() != reply.GetId() {
		t.Fatalf("comment metas: %v", ms)
	}
	evs, ok, err := st.EventsSince(slug, start)
	if err != nil || !ok || len(evs) != 2 || evs[0].GetSeq() != 1 || evs[1].GetSeq() != 2 || evs[0].GetEpoch() == "" || evs[0].GetEpoch() != evs[1].GetEpoch() {
		t.Fatalf("events since start: %v ok=%v err=%v", evs, ok, err)
	}

	// A change, then a no-op, then a failed change: only the first leaves a trace.
	resolve := func(c *artifactav1.Comment, th *artifactav1.Thread) error {
		if c.GetResolved() {
			return domain.ErrNoChange
		}
		c.Resolved, th.ResolvedByEmail = true, "a@x"
		return nil
	}
	for range 2 {
		if found, err := st.UpdateThread(slug, root.GetId(), ev(artifactav1.ThreadEventType_THREAD_EVENT_TYPE_RESOLVED), resolve); !found || err != nil {
			t.Fatalf("resolve: %v %v", found, err)
		}
	}
	boom := errors.New("boom")
	if _, err := st.UpdateThread(slug, root.GetId(), ev(0), func(c *artifactav1.Comment, th *artifactav1.Thread) error {
		c.Resolved, th.ResolvedByEmail = false, "evil"
		return boom
	}); !errors.Is(err, boom) {
		t.Fatalf("fn's error must be returned, got %v", err)
	}
	if ths, _ := st.Threads(slug); len(ths) != 1 || ths[0].GetResolvedByEmail() != "a@x" {
		t.Fatalf("threads: %v", ths)
	}
	cs, _ := st.Comments(slug)
	if len(cs) != 2 || !cs[0].GetResolved() || cs[1].GetResolved() || cs[0].GetBody() != "root" {
		t.Fatalf("comments after resolve: %v", cs)
	}
	cur := domain.EventCursor{Epoch: evs[1].GetEpoch(), Seq: 2}
	if evs, ok, _ := st.EventsSince(slug, cur); !ok || len(evs) != 1 || evs[0].GetType() != artifactav1.ThreadEventType_THREAD_EVENT_TYPE_RESOLVED {
		t.Fatalf("events since 2: %v ok=%v", evs, ok)
	}
	// A reply, another artifact's thread and an unknown id are not threads here.
	for _, miss := range [][2]string{{slug, reply.GetId()}, {"other", root.GetId()}, {slug, "nope"}} {
		if found, err := st.UpdateThread(miss[0], miss[1], ev(0), resolve); found || err != nil {
			t.Errorf("UpdateThread(%v) = %v, %v; want not found", miss, found, err)
		}
	}
	// Cursors that cannot be continued.
	for _, c := range []domain.EventCursor{{Epoch: "other", Seq: 2}, {Epoch: cur.Epoch, Seq: 99}} {
		if _, ok, err := st.EventsSince(slug, c); ok || err != nil {
			t.Errorf("EventsSince(%v) = ok %v, %v; want not continuable", c, ok, err)
		}
	}

	// Writers racing while a reader follows along: the reader must see every event
	// once, in order. With plain auto-increment numbers it would miss some.
	const writers, each = 8, 15
	var wg sync.WaitGroup
	for range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range each {
				c := &artifactav1.Comment{Id: domain.NewSlug(), Slug: slug, Version: 1, ParentId: root.GetId(), Body: "x", CreatedAt: timestamppb.Now()}
				if err := st.RecordComment(c, nil, ev(artifactav1.ThreadEventType_THREAD_EVENT_TYPE_REPLIED)); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	pos, seen, last := domain.EventCursor{Epoch: cur.Epoch, Seq: 3}, 0, false
	for !last {
		select {
		case <-done:
			last = true
		default:
		}
		evs, ok, err := st.EventsSince(slug, pos)
		if err != nil || !ok {
			t.Fatalf("following: ok=%v err=%v", ok, err)
		}
		for _, e := range evs {
			if e.GetSeq() != pos.Seq+1 {
				t.Fatalf("gap: %d after %d", e.GetSeq(), pos.Seq)
			}
			pos.Seq = e.GetSeq()
			seen++
		}
	}
	if seen != writers*each {
		t.Errorf("reader saw %d events, want %d", seen, writers*each)
	}

	// An event recorded while the artifact's lock is held must not wait for it.
	fin := make(chan error, 1)
	go func() {
		fin <- st.WithArtifactLock(slug, func() error {
			_, err := st.UpdateThread(slug, root.GetId(), ev(artifactav1.ThreadEventType_THREAD_EVENT_TYPE_REOPENED), func(c *artifactav1.Comment, _ *artifactav1.Thread) error { c.Resolved = false; return nil })
			return err
		})
	}()
	select {
	case err := <-fin:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("deadlock: an event under the artifact lock waits for itself")
	}
	if cs, _ := st.Comments(slug); cs[0].GetResolved() {
		t.Error("reopen did not clear resolved")
	}
}

func TestFileStore_Conformance(t *testing.T) {
	st, err := infra.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	runStoreConformance(t, st)
	runLockConformance(t, st)
	runThreadConformance(t, st)
	runAppendRawConformance(t, st)
	runServiceAccountConformance(t, st)
}

// Runs only when ARTIFACTA_TEST_DATABASE_URL points at a reachable postgres
// (e.g. an ephemeral cluster). CI without a database skips it.
func TestSQLStore_Conformance(t *testing.T) {
	dsn := os.Getenv("ARTIFACTA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set ARTIFACTA_TEST_DATABASE_URL to run the postgres conformance suite")
	}
	st, err := infra.NewSQLStore(dsn)
	if err != nil {
		t.Fatalf("NewSQLStore: %v", err)
	}
	runStoreConformance(t, st)
	runLockConformance(t, st)
	runThreadConformance(t, st)
	runAppendRawConformance(t, st)
	runServiceAccountConformance(t, st)
}

// TestSQLStore_ReplicasStartTogether: every replica of a rollout that adds tables
// must come up, on an empty database as well as an old one.
func TestSQLStore_ReplicasStartTogether(t *testing.T) {
	dsn := os.Getenv("ARTIFACTA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set ARTIFACTA_TEST_DATABASE_URL to run the postgres conformance suite")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	schema := fmt.Sprintf("together_%d", time.Now().UnixNano())
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = conn.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE") }()

	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := infra.NewSQLStore(dsn + sep + "search_path=" + schema); err != nil {
				t.Errorf("a replica failed to start: %v", err)
			}
		}()
	}
	wg.Wait()
}

// runServiceAccountConformance checks service-account and API-key storage
// (ADR-0028) identically on both backends. Names carry a per-run prefix so it is
// safe to re-run against a non-empty database.
func runServiceAccountConformance(t *testing.T, st api.Store) {
	t.Helper()
	k := fmt.Sprintf("t%d", time.Now().UnixNano())
	now := time.Now().UTC().Truncate(time.Second)
	name := k + "-ci"

	sa := &artifactav1.ServiceAccount{
		Id: domain.NewSlug(), Name: name, Description: "ci bot",
		CreatedBySub: "admin", CreatedByEmail: "admin@example.com", CreatedAt: timestamppb.New(now),
	}
	if err := st.CreateServiceAccount(sa); err != nil {
		t.Fatalf("CreateServiceAccount: %v", err)
	}
	dup := &artifactav1.ServiceAccount{Id: domain.NewSlug(), Name: name, CreatedAt: timestamppb.New(now)}
	if err := st.CreateServiceAccount(dup); !errors.Is(err, domain.ErrSAExists) {
		t.Fatalf("duplicate name: err = %v, want ErrSAExists", err)
	}
	got, ok, err := st.ServiceAccountByName(name)
	if err != nil || !ok || got.GetId() != sa.GetId() || got.GetDescription() != "ci bot" {
		t.Fatalf("ServiceAccountByName = %+v, %v, %v", got, ok, err)
	}
	if byID, ok, _ := st.ServiceAccountByID(sa.GetId()); !ok || byID.GetName() != name {
		t.Fatalf("ServiceAccountByID = %+v, %v", byID, ok)
	}
	if _, ok, _ := st.ServiceAccountByName(k + "-nope"); ok {
		t.Fatal("ServiceAccountByName of unknown name returned ok")
	}
	all, err := st.ListServiceAccounts()
	if err != nil || !containsSA(all, name) {
		t.Fatalf("ListServiceAccounts missing %s (err %v)", name, err)
	}
	// Byte order on both backends, independent of the database collation
	// (which can ignore '-' and put "ci-b" after "cia").
	for _, n := range []string{k + "-b", k + "a", k + "-a"} {
		if err := st.CreateServiceAccount(&artifactav1.ServiceAccount{Id: domain.NewSlug(), Name: n, CreatedAt: timestamppb.New(now)}); err != nil {
			t.Fatalf("CreateServiceAccount(%s): %v", n, err)
		}
	}
	all, _ = st.ListServiceAccounts()
	var mine []string
	for _, x := range all {
		if strings.HasPrefix(x.GetName(), k) {
			mine = append(mine, x.GetName())
		}
	}
	if !sort.StringsAreSorted(mine) {
		t.Fatalf("ListServiceAccounts order = %v, want byte order", mine)
	}

	// Keys: put, lookup by hash, list newest-first, touch, revoke (scoped).
	raw1, hash1, prefix1 := domain.NewAPIKey()
	_, hash2, prefix2 := domain.NewAPIKey()
	k1 := &artifactav1.ApiKey{Id: domain.NewSlug(), ServiceAccountId: sa.GetId(), KeyHash: hash1, Prefix: prefix1,
		CreatedAt: timestamppb.New(now.Add(-time.Hour)), CreatedBySub: "admin"}
	k2 := &artifactav1.ApiKey{Id: domain.NewSlug(), ServiceAccountId: sa.GetId(), KeyHash: hash2, Prefix: prefix2,
		CreatedAt: timestamppb.New(now), ExpiresAt: timestamppb.New(now.AddDate(0, 0, 30))}
	for _, key := range []*artifactav1.ApiKey{k1, k2} {
		if err := st.PutAPIKey(key); err != nil {
			t.Fatalf("PutAPIKey: %v", err)
		}
	}
	gk, ok, err := st.APIKeyByHash(domain.HashAPIKey(raw1))
	if err != nil || !ok || gk.GetId() != k1.GetId() || gk.GetServiceAccountId() != sa.GetId() {
		t.Fatalf("APIKeyByHash = %+v, %v, %v", gk, ok, err)
	}
	if _, ok, _ := st.APIKeyByHash(domain.HashAPIKey("afa_not-a-key")); ok {
		t.Fatal("APIKeyByHash of unknown key returned ok")
	}
	keys, err := st.ListAPIKeys(sa.GetId())
	if err != nil || len(keys) != 2 || keys[0].GetId() != k2.GetId() {
		t.Fatalf("ListAPIKeys = %d keys (first %v), err %v; want 2, newest first", len(keys), keys, err)
	}
	if err := st.TouchAPIKey(k1.GetId(), now); err != nil {
		t.Fatalf("TouchAPIKey: %v", err)
	}
	if gk, _, _ := st.APIKeyByHash(hash1); !gk.GetLastUsedAt().AsTime().Equal(now) {
		t.Fatalf("last_used_at = %v, want %v", gk.GetLastUsedAt().AsTime(), now)
	}
	if ok, err := st.RevokeAPIKey("other-sa", k1.GetId(), now); err != nil || ok {
		t.Fatalf("RevokeAPIKey across accounts = %v, %v; want false", ok, err)
	}
	if ok, err := st.RevokeAPIKey(sa.GetId(), k1.GetId(), now); err != nil || !ok {
		t.Fatalf("RevokeAPIKey = %v, %v; want true", ok, err)
	}
	if ok, _ := st.RevokeAPIKey(sa.GetId(), k1.GetId(), now); ok {
		t.Fatal("second RevokeAPIKey returned true")
	}
	if gk, _, _ := st.APIKeyByHash(hash1); gk.GetRevokedAt() == nil {
		t.Fatal("revoked key has no revoked_at")
	}

	// Disable: once, keeps the row, and the name stays taken.
	if ok, err := st.DisableServiceAccount(name, "admin", now); err != nil || !ok {
		t.Fatalf("DisableServiceAccount = %v, %v", ok, err)
	}
	if ok, _ := st.DisableServiceAccount(name, "admin", now); ok {
		t.Fatal("second DisableServiceAccount returned true")
	}
	if ok, _ := st.DisableServiceAccount(k+"-nope", "admin", now); ok {
		t.Fatal("DisableServiceAccount of unknown name returned true")
	}
	if d, _, _ := st.ServiceAccountByName(name); d.GetDisabledAt() == nil || d.GetDisabledBySub() != "admin" {
		t.Fatalf("disabled account = %+v", d)
	}
	reuse := &artifactav1.ServiceAccount{Id: domain.NewSlug(), Name: name, CreatedAt: timestamppb.New(now)}
	if err := st.CreateServiceAccount(reuse); !errors.Is(err, domain.ErrSAExists) {
		t.Fatalf("reusing a disabled name: err = %v, want ErrSAExists", err)
	}
}

func containsSA(sas []*artifactav1.ServiceAccount, name string) bool {
	for _, sa := range sas {
		if sa.GetName() == name {
			return true
		}
	}
	return false
}

func containsSlug(arts []*artifactav1.Artifact, slug string) bool {
	for _, a := range arts {
		if a.GetSlug() == slug {
			return true
		}
	}
	return false
}

// TestStoredRecordsTolerateUnknownFields: this version must start and read on data
// written by a newer one. 0.3.0 could not, which is why ADR-0032 exists.
func TestStoredRecordsTolerateUnknownFields(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"artifacts.json":    `{"s":{"slug":"s","ownerSub":"o","fromTheFuture":1}}`,
		"versions.json":     `[{"slug":"s","n":1,"fromTheFuture":{"a":1}}]`,
		"comments.json":     `[{"id":"c","slug":"s","version":1,"body":"hi","fromTheFuture":"x"}]`,
		"threads.json":      `[{"id":"c","slug":"s","fromTheFuture":[1]}]`,
		"comment_meta.json": `[{"commentId":"c","slug":"s","via":"bot","fromTheFuture":true}]`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	st, err := infra.NewFileStore(dir)
	if err != nil {
		t.Fatalf("a newer version's data must not stop the store: %v", err)
	}
	if cs, _ := st.Comments("s"); len(cs) != 1 || cs[0].GetBody() != "hi" {
		t.Errorf("comments: %v", cs)
	}
}

// TestFileStoreThreadsPersist: facts survive a restart; events start a new epoch,
// so an old cursor asks for a resync.
func TestFileStoreThreadsPersist(t *testing.T) {
	dir := t.TempDir()
	st, err := infra.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	c := &artifactav1.Comment{Id: "c", Slug: "s", Version: 1, Body: "hi", CreatedAt: timestamppb.Now()}
	if err := st.RecordComment(c, &artifactav1.CommentMeta{CommentId: "c", Slug: "s", Via: "bot"}, &artifactav1.ThreadEvent{Slug: "s", ThreadId: "c"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutThread(&artifactav1.Thread{Id: "c", Slug: "s", AcknowledgedByEmail: "a@x"}); err != nil {
		t.Fatal(err)
	}
	old, _ := st.LatestEventCursor("s")

	st, err = infra.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	ths, _ := st.Threads("s")
	ms, _ := st.CommentMetas("s")
	if len(ths) != 1 || ths[0].GetAcknowledgedByEmail() != "a@x" || len(ms) != 1 || ms[0].GetVia() != "bot" {
		t.Errorf("lost on restart: %v %v", ths, ms)
	}
	if _, ok, _ := st.EventsSince("s", old); ok {
		t.Error("a cursor from before the restart must not be continuable")
	}
}
