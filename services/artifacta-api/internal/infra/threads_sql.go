package infra

import (
	"errors"
	"fmt"

	artifactav1 "github.com/agarwalvivek29/here.now/packages/schema/generated/go/artifacta/v1"
	"github.com/agarwalvivek29/here.now/services/artifacta-api/internal/domain"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type threadRow struct {
	ID   string `gorm:"primaryKey;size:64"` // the root comment's id
	Slug string `gorm:"index;size:64"`
	Data string `gorm:"type:jsonb"` // protojson(Thread)
}

func (threadRow) TableName() string { return "threads" }

type commentMetaRow struct {
	CommentID string `gorm:"primaryKey;size:64"`
	Slug      string `gorm:"index;size:64"`
	Data      string `gorm:"type:jsonb"` // protojson(CommentMeta)
}

func (commentMetaRow) TableName() string { return "comment_meta" }

type threadEventRow struct {
	Slug string `gorm:"primaryKey;size:64"`
	Seq  int64  `gorm:"primaryKey;autoIncrement:false"`
	Data string `gorm:"type:jsonb"` // protojson(ThreadEvent)
}

func (threadEventRow) TableName() string { return "thread_events" }

// withEventsLock runs fn in a transaction that may record events for slug. The
// lock is the transaction's first statement, so nothing is read before it and
// events commit in seq order: a reader can never see seq 6 and later find a 5.
// It uses a different key from WithArtifactLock, which may already be held.
func (s *SQLStore) withEventsLock(slug string, fn func(tx *gorm.DB) error) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "events:"+slug).Error; err != nil {
			return fmt.Errorf("lock events: %w", err)
		}
		return fn(tx)
	})
}

// addEvent numbers and stores ev. tx must come from withEventsLock.
func addEvent(tx *gorm.DB, ev *artifactav1.ThreadEvent) error {
	newest, err := newestEvent(tx, ev.GetSlug())
	if err != nil {
		return err
	}
	ev = proto.Clone(ev).(*artifactav1.ThreadEvent)
	ev.Epoch, ev.Seq = newest.GetEpoch(), newest.GetSeq()+1
	if newest == nil {
		ev.Epoch = domain.NewSlug()
	}
	data, err := protojson.Marshal(ev)
	if err != nil {
		return err
	}
	if err := tx.Create(&threadEventRow{Slug: ev.GetSlug(), Seq: ev.GetSeq(), Data: string(data)}).Error; err != nil {
		return err
	}
	return tx.Where("slug = ? AND seq <= ?", ev.GetSlug(), ev.GetSeq()-maxThreadEvents).Delete(&threadEventRow{}).Error
}

// newestEvent returns the last event of slug, or nil.
func newestEvent(db *gorm.DB, slug string) (*artifactav1.ThreadEvent, error) {
	var row threadEventRow
	err := db.Where("slug = ?", slug).Order("seq DESC").Limit(1).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ev := &artifactav1.ThreadEvent{}
	return ev, decode([]byte(row.Data), ev)
}

// RecordComment stores a new comment, its optional extra facts and its event in
// one transaction.
func (s *SQLStore) RecordComment(c *artifactav1.Comment, meta *artifactav1.CommentMeta, ev *artifactav1.ThreadEvent) error {
	return s.withEventsLock(c.GetSlug(), func(tx *gorm.DB) error {
		if err := (&SQLStore{db: tx}).AddComment(c); err != nil {
			return err
		}
		if meta != nil {
			if err := putCommentMeta(tx, meta); err != nil {
				return err
			}
		}
		return addEvent(tx, ev)
	})
}

// UpdateThread changes the thread whose root comment is id, in one transaction.
func (s *SQLStore) UpdateThread(slug, id string, ev *artifactav1.ThreadEvent, fn func(root *artifactav1.Comment, t *artifactav1.Thread) error) (bool, error) {
	found := false
	err := s.withEventsLock(slug, func(tx *gorm.DB) error {
		var crow commentRow
		// FOR UPDATE: a 0.3 replica resolving the same comment does not take the
		// events lock.
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("slug = ? AND id = ?", slug, id).Take(&crow).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		root := &artifactav1.Comment{}
		if err := decode([]byte(crow.Data), root); err != nil {
			return err
		}
		if root.GetParentId() != "" {
			return nil // a reply is not a thread
		}
		found = true
		was := root.GetResolved()

		t := &artifactav1.Thread{Id: id, Slug: slug}
		var trow threadRow
		switch err := tx.Where("id = ?", id).Take(&trow).Error; {
		case err == nil:
			if err := decode([]byte(trow.Data), t); err != nil {
				return err
			}
		case !errors.Is(err, gorm.ErrRecordNotFound):
			return err
		}
		if err := fn(root, t); err != nil {
			if errors.Is(err, domain.ErrNoChange) {
				return nil
			}
			return err
		}
		if root.GetResolved() != was {
			// Change the one field in place, so fields a newer version may have
			// stored in this comment survive.
			if err := tx.Exec("UPDATE comments SET data = jsonb_set(data, '{resolved}', to_jsonb(?::boolean)) WHERE id = ?", root.GetResolved(), id).Error; err != nil {
				return err
			}
		}
		if err := putThread(tx, t); err != nil {
			return err
		}
		return addEvent(tx, ev)
	})
	return found, err
}

func putThread(db *gorm.DB, t *artifactav1.Thread) error {
	data, err := protojson.Marshal(t)
	if err != nil {
		return err
	}
	return db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}}, DoUpdates: clause.AssignmentColumns([]string{"data"}),
	}).Create(&threadRow{ID: t.GetId(), Slug: t.GetSlug(), Data: string(data)}).Error
}

func putCommentMeta(db *gorm.DB, m *artifactav1.CommentMeta) error {
	data, err := protojson.Marshal(m)
	if err != nil {
		return err
	}
	return db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "comment_id"}}, DoUpdates: clause.AssignmentColumns([]string{"data"}),
	}).Create(&commentMetaRow{CommentID: m.GetCommentId(), Slug: m.GetSlug(), Data: string(data)}).Error
}

func (s *SQLStore) PutThread(t *artifactav1.Thread) error { return putThread(s.db, t) }

func (s *SQLStore) PutCommentMeta(m *artifactav1.CommentMeta) error { return putCommentMeta(s.db, m) }

func (s *SQLStore) Threads(slug string) ([]*artifactav1.Thread, error) {
	var rows []threadRow
	if err := s.db.Where("slug = ?", slug).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*artifactav1.Thread, 0, len(rows))
	for _, r := range rows {
		t := &artifactav1.Thread{}
		if err := decode([]byte(r.Data), t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

func (s *SQLStore) CommentMetas(slug string) ([]*artifactav1.CommentMeta, error) {
	var rows []commentMetaRow
	if err := s.db.Where("slug = ?", slug).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*artifactav1.CommentMeta, 0, len(rows))
	for _, r := range rows {
		m := &artifactav1.CommentMeta{}
		if err := decode([]byte(r.Data), m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func (s *SQLStore) LatestEventCursor(slug string) (domain.EventCursor, error) {
	ev, err := newestEvent(s.db, slug)
	return domain.EventCursor{Epoch: ev.GetEpoch(), Seq: ev.GetSeq()}, err
}

func (s *SQLStore) EventsSince(slug string, cur domain.EventCursor) ([]*artifactav1.ThreadEvent, bool, error) {
	newest, err := newestEvent(s.db, slug)
	if err != nil {
		return nil, false, err
	}
	var after []*artifactav1.ThreadEvent
	if newest.GetSeq() > cur.Seq {
		var rows []threadEventRow
		if err := s.db.Where("slug = ? AND seq > ?", slug, cur.Seq).Order("seq").Find(&rows).Error; err != nil {
			return nil, false, err
		}
		for _, r := range rows {
			ev := &artifactav1.ThreadEvent{}
			if err := decode([]byte(r.Data), ev); err != nil {
				return nil, false, err
			}
			after = append(after, ev)
		}
	}
	if !cur.EventsAfter(newest, after) {
		return nil, false, nil
	}
	return after, true, nil
}
