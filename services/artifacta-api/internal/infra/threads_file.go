package infra

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"

	artifactav1 "github.com/agarwalvivek29/here.now/packages/schema/generated/go/artifacta/v1"
	"github.com/agarwalvivek29/here.now/services/artifacta-api/internal/domain"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// maxThreadEvents is how many events are kept per artifact.
const maxThreadEvents = 1000

// fileEvents holds one artifact's thread events. Memory only: writing them out
// would rewrite the whole file under the mutex that also guards sign-in. A
// restart starts a new epoch, which tells waiting clients to list again.
type fileEvents struct {
	epoch string
	last  int64
	evs   []*artifactav1.ThreadEvent
}

func (s *FileStore) threadsPath() string     { return filepath.Join(s.dir, "threads.json") }
func (s *FileStore) commentMetaPath() string { return filepath.Join(s.dir, "comment_meta.json") }

func (s *FileStore) loadThreads() error {
	if err := loadList(s.threadsPath(), func() *artifactav1.Thread { return &artifactav1.Thread{} },
		func(t *artifactav1.Thread) { s.threads[t.GetId()] = t }); err != nil {
		return err
	}
	return loadList(s.commentMetaPath(), func() *artifactav1.CommentMeta { return &artifactav1.CommentMeta{} },
		func(m *artifactav1.CommentMeta) { s.commentMeta[m.GetCommentId()] = m })
}

func loadList[M proto.Message](path string, mk func() M, add func(M)) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var raw []json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	for _, msg := range raw {
		m := mk()
		if err := decode(msg, m); err != nil {
			return err
		}
		add(m)
	}
	return nil
}

// saveMap writes every record in m, ordered by key so the file is stable.
func saveMap[M proto.Message](path string, m map[string]M) error {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]json.RawMessage, 0, len(keys))
	for _, k := range keys {
		b, err := protojson.Marshal(m[k])
		if err != nil {
			return err
		}
		out = append(out, b)
	}
	return writeJSON(path, out)
}

// putRecord stores m under id and saves the file, or leaves everything as it was.
func putRecord[M proto.Message](path string, records map[string]M, id string, m M) error {
	old, had := records[id]
	records[id] = proto.Clone(m).(M)
	err := saveMap(path, records)
	if err != nil {
		if had {
			records[id] = old
		} else {
			delete(records, id)
		}
	}
	return err
}

// addEvent numbers ev and keeps it. Callers hold s.mu, so seq order is the order
// in which changes became visible.
func (s *FileStore) addEvent(ev *artifactav1.ThreadEvent) {
	e := s.events[ev.GetSlug()]
	if e == nil {
		e = &fileEvents{epoch: domain.NewSlug()}
		s.events[ev.GetSlug()] = e
	}
	ev = proto.Clone(ev).(*artifactav1.ThreadEvent)
	e.last++
	ev.Epoch, ev.Seq = e.epoch, e.last
	e.evs = append(e.evs, ev)
	if len(e.evs) > maxThreadEvents {
		e.evs = append([]*artifactav1.ThreadEvent(nil), e.evs[len(e.evs)-maxThreadEvents:]...)
	}
}

// RecordComment stores a new comment, its optional extra facts and its event. The
// files are written one after the other: meta first, because meta without its
// comment is harmless and a comment without its meta is not.
func (s *FileStore) RecordComment(c *artifactav1.Comment, meta *artifactav1.CommentMeta, ev *artifactav1.ThreadEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if meta != nil {
		if err := putRecord(s.commentMetaPath(), s.commentMeta, meta.GetCommentId(), meta); err != nil {
			return err
		}
	}
	s.comments = append(s.comments, proto.Clone(c).(*artifactav1.Comment))
	if err := s.persistComments(); err != nil {
		s.comments = s.comments[:len(s.comments)-1]
		return err
	}
	s.addEvent(ev)
	return nil
}

// UpdateThread changes the thread whose root comment is id. The comment is saved
// before the thread: if the process dies in between, the thread is resolved but
// does not say by whom.
func (s *FileStore) UpdateThread(slug, id string, ev *artifactav1.ThreadEvent, fn func(root *artifactav1.Comment, t *artifactav1.Thread) error) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := -1
	for j, c := range s.comments {
		if c.GetSlug() == slug && c.GetId() == id && c.GetParentId() == "" {
			i = j
			break
		}
	}
	if i < 0 {
		return false, nil
	}
	old := s.comments[i]
	root := proto.Clone(old).(*artifactav1.Comment)
	t := &artifactav1.Thread{Id: id, Slug: slug}
	if cur, ok := s.threads[id]; ok {
		t = proto.Clone(cur).(*artifactav1.Thread)
	}
	if err := fn(root, t); err != nil {
		if errors.Is(err, domain.ErrNoChange) {
			return true, nil
		}
		return true, err
	}
	if root.GetResolved() != old.GetResolved() {
		next := proto.Clone(old).(*artifactav1.Comment)
		next.Resolved = root.GetResolved()
		s.comments[i] = next
		if err := s.persistComments(); err != nil {
			s.comments[i] = old
			return true, err
		}
	}
	if err := putRecord(s.threadsPath(), s.threads, id, t); err != nil {
		return true, err
	}
	s.addEvent(ev)
	return true, nil
}

func (s *FileStore) Threads(slug string) ([]*artifactav1.Thread, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*artifactav1.Thread
	for _, t := range s.threads {
		if t.GetSlug() == slug {
			out = append(out, t)
		}
	}
	return out, nil
}

func (s *FileStore) CommentMetas(slug string) ([]*artifactav1.CommentMeta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*artifactav1.CommentMeta
	for _, m := range s.commentMeta {
		if m.GetSlug() == slug {
			out = append(out, m)
		}
	}
	return out, nil
}

func (s *FileStore) PutThread(t *artifactav1.Thread) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return putRecord(s.threadsPath(), s.threads, t.GetId(), t)
}

func (s *FileStore) PutCommentMeta(m *artifactav1.CommentMeta) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return putRecord(s.commentMetaPath(), s.commentMeta, m.GetCommentId(), m)
}

func (s *FileStore) LatestEventCursor(slug string) (domain.EventCursor, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.events[slug]; e != nil {
		return domain.EventCursor{Epoch: e.epoch, Seq: e.last}, nil
	}
	return domain.EventCursor{}, nil
}

func (s *FileStore) EventsSince(slug string, cur domain.EventCursor) ([]*artifactav1.ThreadEvent, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var newest *artifactav1.ThreadEvent
	var after []*artifactav1.ThreadEvent
	if e := s.events[slug]; e != nil && len(e.evs) > 0 {
		newest = e.evs[len(e.evs)-1]
		i := sort.Search(len(e.evs), func(i int) bool { return e.evs[i].GetSeq() > cur.Seq })
		after = append(after, e.evs[i:]...)
	}
	if !cur.EventsAfter(newest, after) {
		return nil, false, nil
	}
	return after, true, nil
}
