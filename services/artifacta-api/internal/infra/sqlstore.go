// SQLStore is the horizontally-scalable metadata store (ADR-0009): a GORM-backed
// adapter that satisfies the same interface as FileStore, so the deployer picks
// the backend and the rest of the app is unchanged. It is schema-first-safe: the
// GORM models below are thin STORAGE ENVELOPES (a primary key, the columns we
// filter on, and a jsonb `data` column holding the protojson of the domain
// message) — the domain types stay the generated proto messages, never redefined.
//
// Migrations auto-apply: NewSQLStore runs GORM AutoMigrate on startup, so a
// deployment that bumps the binary picks up new columns/indexes without a manual
// migration step.
package infra

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	artifactav1 "github.com/agarwalvivek29/here.now/packages/schema/generated/go/artifacta/v1"
	"github.com/agarwalvivek29/here.now/services/artifacta-api/internal/domain"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/protobuf/encoding/protojson"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

// ── storage envelopes (NOT domain types) ────────────────────────────────────

type artifactRow struct {
	Slug       string  `gorm:"primaryKey;size:64"`
	OwnerSub   string  `gorm:"index;size:255"`
	OwnerEmail string  `gorm:"index;size:255"` // denormalized from Artifact.owner_email for search (ADR-0025); may be empty on pre-0024 rows
	Visibility int32   `gorm:"index"`
	Label      *string `gorm:"uniqueIndex;size:63"` // nil = no label; NULLs don't collide, so the unique index IS the anti-double-assign guard
	Data       string  `gorm:"type:jsonb"`          // protojson(Artifact)
}

func (artifactRow) TableName() string { return "artifacts" }

type grantRow struct {
	ID           uint   `gorm:"primaryKey;autoIncrement"`
	Slug         string `gorm:"index;size:64"`
	GranteeSub   string `gorm:"index;size:255"`
	GranteeEmail string `gorm:"index;size:255"`
	Data         string `gorm:"type:jsonb"` // protojson(Grant)
}

func (grantRow) TableName() string { return "grants" }

type versionRow struct {
	Slug string `gorm:"primaryKey;size:64"`
	N    int32  `gorm:"primaryKey"`
	Data string `gorm:"type:jsonb"` // protojson(ArtifactVersion)
}

func (versionRow) TableName() string { return "artifact_versions" }

type commentRow struct {
	ID      string `gorm:"primaryKey;size:64"`
	Slug    string `gorm:"index;size:64"`
	Version int32  `gorm:"index"`
	Data    string `gorm:"type:jsonb"` // protojson(Comment)
}

func (commentRow) TableName() string { return "comments" }

type auditRow struct {
	Seq  int64  `gorm:"primaryKey"` // assigned explicitly (chain order), not autoincrement
	Hash string `gorm:"size:64"`    // chain head lookup
	Data string `gorm:"type:jsonb"` // protojson(AuditEvent)
}

func (auditRow) TableName() string { return "audit_events" }

// ── store ───────────────────────────────────────────────────────────────────

type SQLStore struct {
	db      *gorm.DB
	writers chan struct{} // see WithArtifactLock
}

// NewSQLStore opens the postgres database at dsn and auto-migrates the schema.
// AutoMigrate is additive (creates tables, adds missing columns/indexes) so an
// upgraded binary self-applies its schema changes on boot.
func NewSQLStore(dsn string) (*SQLStore, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, errors.New("postgres store selected but ARTIFACTA_DATABASE_URL is empty")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger:                 logger.Default.LogMode(logger.Silent),
		SkipDefaultTransaction: true,
	})
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	// Replicas start together on a rollout. Without a lock they race to create the
	// same new table and all but one fail to start.
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended('artifacta:migrate', 0))").Error; err != nil {
			return err
		}
		return tx.AutoMigrate(&artifactRow{}, &grantRow{}, &versionRow{}, &commentRow{}, &auditRow{}, &serviceAccountRow{}, &apiKeyRow{},
			&threadRow{}, &commentMetaRow{}, &threadEventRow{})
	})
	if err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return &SQLStore{db: db, writers: make(chan struct{}, maxArtifactWriters)}, nil
}

// isUniqueViolation reports whether err is a postgres unique-constraint violation
// (SQLSTATE 23505) — the label double-assign backstop when two claims race.
func isUniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

const (
	// artifactLockTimeout bounds how long a writer waits for another writer of
	// the same artifact, which may be uploading up to 25 MiB.
	artifactLockTimeout = 60 * time.Second
	// maxArtifactWriters caps how many writers per process hold or wait for an
	// artifact lock. Each keeps a connection, and needs another one to write.
	maxArtifactWriters = 16
)

// WithArtifactLock serialises fn per artifact across replicas. It holds a
// transaction-scoped advisory lock rather than a row lock, because fn writes the
// artifact row from other connections and would wait for itself. The lock goes
// away with the connection if the process dies. Two slugs whose hashes collide
// only wait for each other. It deliberately takes no request context: a client
// that disconnects would end the transaction and free the lock while fn is still
// writing. Returns domain.ErrBusy when the lock cannot be had in time.
func (s *SQLStore) WithArtifactLock(slug string, fn func() error) error {
	select {
	case s.writers <- struct{}{}:
		defer func() { <-s.writers }()
	case <-time.After(artifactLockTimeout):
		return domain.ErrBusy
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(fmt.Sprintf("SET LOCAL lock_timeout = %d", artifactLockTimeout.Milliseconds())).Error; err != nil {
			return err
		}
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "artifact:"+slug).Error; err != nil {
			var pg *pgconn.PgError
			if errors.As(err, &pg) && pg.Code == "55P03" { // lock_not_available
				return domain.ErrBusy
			}
			return fmt.Errorf("lock artifact: %w", err)
		}
		return fn()
	})
}

// ── artifacts ────────────────────────────────────────────────────────────────

func (s *SQLStore) PutArtifact(a *artifactav1.Artifact) error {
	data, err := protojson.Marshal(a)
	if err != nil {
		return err
	}
	row := artifactRow{Slug: a.GetSlug(), OwnerSub: a.GetOwnerSub(), OwnerEmail: a.GetOwnerEmail(), Visibility: int32(a.GetVisibility()), Data: string(data)}
	if a.GetLabel() != "" {
		l := a.GetLabel()
		row.Label = &l
	}
	return s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "slug"}},
		DoUpdates: clause.AssignmentColumns([]string{"owner_sub", "owner_email", "visibility", "label", "data"}),
	}).Create(&row).Error
}

func (s *SQLStore) GetArtifact(slug string) (*artifactav1.Artifact, bool, error) {
	var row artifactRow
	err := s.db.First(&row, "slug = ?", slug).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	a := &artifactav1.Artifact{}
	if err := decode([]byte(row.Data), a); err != nil {
		return nil, false, err
	}
	return a, true, nil
}

func (s *SQLStore) listArtifacts(where string, args ...any) ([]*artifactav1.Artifact, error) {
	var rows []artifactRow
	if err := s.db.Where(where, args...).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*artifactav1.Artifact, 0, len(rows))
	for _, r := range rows {
		a := &artifactav1.Artifact{}
		if err := decode([]byte(r.Data), a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

func (s *SQLStore) ListByOwner(sub string) ([]*artifactav1.Artifact, error) {
	return s.listArtifacts("owner_sub = ?", sub)
}

// AllArtifacts returns every artifact regardless of owner/visibility/grant — the
// full enumeration migration drives from (ADR-0026). A full-table scan, acceptable
// for the one-shot migrate command (off the hot path).
func (s *SQLStore) AllArtifacts() ([]*artifactav1.Artifact, error) {
	return s.listArtifacts("1 = 1")
}

func (s *SQLStore) ListByVisibility(v artifactav1.Visibility) ([]*artifactav1.Artifact, error) {
	return s.listArtifacts("visibility = ?", int32(v))
}

// ListByGrantee mirrors FileStore: strictly subject-based "shared with me"
// (grantee_sub), joined to still-existing artifacts, deduped.
func (s *SQLStore) ListByGrantee(sub string) ([]*artifactav1.Artifact, error) {
	var slugs []string
	if err := s.db.Model(&grantRow{}).Distinct().Where("grantee_sub = ? AND grantee_sub <> ''", sub).Pluck("slug", &slugs).Error; err != nil {
		return nil, err
	}
	if len(slugs) == 0 {
		return nil, nil
	}
	return s.listArtifacts("slug IN ?", slugs)
}

// SearchArtifacts (ADR-0025) runs the whole query — visibility union, filters,
// count, and one page — in Postgres. Visibility is enforced in SQL so results are
// always a subset of what CanView permits. Grantee-email matching is scoped to the
// viewer's OWN artifacts via a join, so a foreign share-list is never probed.
//
// title / created_at live inside the jsonb `data` blob (the store is schema-first,
// Rule 12), so they are read with the `->>` operator; owner_email / slug / label /
// visibility are real columns. The result parity with FileStore's in-memory path
// is verified by the store-conformance suite.
func (s *SQLStore) SearchArtifacts(q domain.SearchQuery) ([]*artifactav1.Artifact, int, error) {
	q.Normalize()

	// applyScope builds a fresh query with the visible-set union + filters. It is
	// rebuilt for Count and for the page fetch so a finisher on one never bleeds
	// clauses into the other.
	applyScope := func() *gorm.DB {
		grantedSlugs := s.db.Model(&grantRow{}).Select("slug").
			Where("grantee_sub = ? OR (grantee_email <> '' AND lower(grantee_email) = lower(?))", q.ViewerSub, q.ViewerEmail)
		// Mirror CanView: owner (any visibility), ORG, or a grant on an INVITED
		// artifact (a grant on a PRIVATE/LINK artifact does not admit the grantee).
		db := s.db.Model(&artifactRow{}).
			Where("owner_sub = ? OR visibility = ? OR (visibility = ? AND slug IN (?))",
				q.ViewerSub,
				int32(artifactav1.Visibility_VISIBILITY_ORG),
				int32(artifactav1.Visibility_VISIBILITY_INVITED), grantedSlugs)

		if q.Text != "" {
			like := "%" + strings.ToLower(q.Text) + "%"
			db = db.Where("lower(data->>'title') LIKE ? OR lower(slug) LIKE ? OR lower(coalesce(label,'')) LIKE ? OR lower(coalesce(data->>'description','')) LIKE ?", like, like, like, like)
		}
		if q.Email != "" {
			like := "%" + strings.ToLower(q.Email) + "%"
			// grantee_email is matched ONLY on the viewer's own artifacts (join to
			// artifacts on owner_sub); owner_email is a plain column match.
			ownedGrantees := s.db.Table("grants").Select("grants.slug").
				Joins("JOIN artifacts ON artifacts.slug = grants.slug").
				Where("artifacts.owner_sub = ? AND grants.grantee_email <> '' AND lower(grants.grantee_email) LIKE ?", q.ViewerSub, like)
			db = db.Where("lower(coalesce(owner_email,'')) LIKE ? OR slug IN (?)", like, ownedGrantees)
		}
		if q.Visibility != nil {
			db = db.Where("visibility = ?", int32(*q.Visibility))
		}
		return db
	}

	var total int64
	if err := applyScope().Count(&total).Error; err != nil {
		return nil, 0, err
	}

	orderCol := "data->>'created_at'"
	if q.SortBy == domain.SortByTitle {
		orderCol = "lower(data->>'title')"
	}
	dir := "ASC"
	if q.SortDesc {
		dir = "DESC"
	}
	order := orderCol + " " + dir + ", slug ASC"

	var rows []artifactRow
	offset := int((q.Page - 1) * q.PageSize)
	if err := applyScope().Order(order).Limit(int(q.PageSize)).Offset(offset).Find(&rows).Error; err != nil {
		return nil, 0, err
	}

	out := make([]*artifactav1.Artifact, 0, len(rows))
	for _, r := range rows {
		a := &artifactav1.Artifact{}
		if err := decode([]byte(r.Data), a); err != nil {
			return nil, 0, err
		}
		out = append(out, a)
	}
	return out, int(total), nil
}

// ── labels (ADR-0017) ────────────────────────────────────────────────────────

// SetLabel atomically claims label for slug. Uniqueness is enforced by the
// unique index on artifacts.label; the in-transaction check handles the common
// path and a racing claim is caught as a 23505 unique violation. Returns false
// (nothing written) when the label is held by another artifact or slug is absent.
func (s *SQLStore) SetLabel(slug, label string) (bool, error) {
	var claimed bool
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var row artifactRow
		if e := tx.First(&row, "slug = ?", slug).Error; e != nil {
			if errors.Is(e, gorm.ErrRecordNotFound) {
				return nil // slug absent → claimed stays false
			}
			return e
		}
		var other artifactRow
		e := tx.First(&other, "label = ?", label).Error
		if e == nil && other.Slug != slug {
			return nil // taken by another → claimed stays false
		}
		if e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		a := &artifactav1.Artifact{}
		if e := decode([]byte(row.Data), a); e != nil {
			return e
		}
		a.Label = label
		data, e := protojson.Marshal(a)
		if e != nil {
			return e
		}
		lbl := label
		if e := tx.Model(&artifactRow{}).Where("slug = ?", slug).
			Updates(map[string]any{"label": &lbl, "data": string(data)}).Error; e != nil {
			return e
		}
		claimed = true
		return nil
	})
	if isUniqueViolation(err) {
		return false, nil // lost a race → not claimed, no error
	}
	return claimed, err
}

func (s *SQLStore) SlugForLabel(label string) (string, bool, error) {
	var row artifactRow
	err := s.db.Select("slug").First(&row, "label = ?", label).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return row.Slug, true, nil
}

// ── grants ───────────────────────────────────────────────────────────────────

func (s *SQLStore) AddGrant(g *artifactav1.Grant) error {
	data, err := protojson.Marshal(g)
	if err != nil {
		return err
	}
	return s.db.Create(&grantRow{Slug: g.GetSlug(), GranteeSub: g.GetGranteeSub(), GranteeEmail: g.GetGranteeEmail(), Data: string(data)}).Error
}

func (s *SQLStore) Grants(slug string) ([]*artifactav1.Grant, error) {
	var rows []grantRow
	if err := s.db.Where("slug = ?", slug).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*artifactav1.Grant, 0, len(rows))
	for _, r := range rows {
		g := &artifactav1.Grant{}
		if err := decode([]byte(r.Data), g); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, nil
}

func (s *SQLStore) RemoveGrant(slug, id string) (bool, error) {
	res := s.db.Where("slug = ? AND (grantee_sub = ? OR lower(grantee_email) = lower(?))", slug, id, id).Delete(&grantRow{})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// ── versions ─────────────────────────────────────────────────────────────────

func (s *SQLStore) AddVersion(v *artifactav1.ArtifactVersion) error {
	data, err := protojson.Marshal(v)
	if err != nil {
		return err
	}
	return s.db.Create(&versionRow{Slug: v.GetSlug(), N: v.GetN(), Data: string(data)}).Error
}

func (s *SQLStore) Versions(slug string) ([]*artifactav1.ArtifactVersion, error) {
	var rows []versionRow
	if err := s.db.Where("slug = ?", slug).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*artifactav1.ArtifactVersion, 0, len(rows))
	for _, r := range rows {
		v := &artifactav1.ArtifactVersion{}
		if err := decode([]byte(r.Data), v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].GetN() < out[j].GetN() })
	return out, nil
}

func (s *SQLStore) GetVersion(slug string, n int32) (*artifactav1.ArtifactVersion, bool, error) {
	var row versionRow
	err := s.db.First(&row, "slug = ? AND n = ?", slug, n).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	v := &artifactav1.ArtifactVersion{}
	if err := decode([]byte(row.Data), v); err != nil {
		return nil, false, err
	}
	return v, true, nil
}

// ── comments ─────────────────────────────────────────────────────────────────

func (s *SQLStore) AddComment(c *artifactav1.Comment) error {
	data, err := protojson.Marshal(c)
	if err != nil {
		return err
	}
	return s.db.Create(&commentRow{ID: c.GetId(), Slug: c.GetSlug(), Version: c.GetVersion(), Data: string(data)}).Error
}

func (s *SQLStore) Comments(slug string) ([]*artifactav1.Comment, error) {
	var rows []commentRow
	if err := s.db.Where("slug = ?", slug).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*artifactav1.Comment, 0, len(rows))
	for _, r := range rows {
		c := &artifactav1.Comment{}
		if err := decode([]byte(r.Data), c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].GetCreatedAt().AsTime().Before(out[j].GetCreatedAt().AsTime())
	})
	return out, nil
}

// ── audit (hash-chained) ─────────────────────────────────────────────────────

// Append writes one hash-chained audit row. Serialized in a transaction so the
// seq/prev_hash it chains onto cannot be raced by a concurrent append.
func (s *SQLStore) Append(ev *artifactav1.AuditEvent) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var last auditRow
		e := tx.Order("seq DESC").First(&last).Error
		if e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		ev.Seq = last.Seq + 1
		ev.PrevHash = last.Hash
		ev.Hash = hashEvent(ev)
		data, e := protojson.Marshal(ev)
		if e != nil {
			return e
		}
		return tx.Create(&auditRow{Seq: ev.GetSeq(), Hash: ev.GetHash(), Data: string(data)}).Error
	})
}

// AppendRaw inserts ev VERBATIM, preserving its seq/prev_hash/hash exactly with no
// re-chaining (ADR-0026) — migration-only, never a publish path. Resumable: a row
// with the same seq and an identical hash is a no-op (idempotent resume); the same
// seq with a different hash is an error (a divergent/foreign trail is refused, not
// overwritten). The transaction makes the check-then-insert atomic.
func (s *SQLStore) AppendRaw(ev *artifactav1.AuditEvent) error {
	data, err := protojson.Marshal(ev)
	if err != nil {
		return err
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		var existing auditRow
		e := tx.Where("seq = ?", ev.GetSeq()).First(&existing).Error
		switch {
		case e == nil:
			if existing.Hash == ev.GetHash() {
				return nil // already migrated — idempotent resume
			}
			return fmt.Errorf("audit event seq %d already present with a different hash (divergent trail)", ev.GetSeq())
		case errors.Is(e, gorm.ErrRecordNotFound):
			return tx.Create(&auditRow{Seq: ev.GetSeq(), Hash: ev.GetHash(), Data: string(data)}).Error
		default:
			return e
		}
	})
}

// AuditEvents returns every audit row in seq order (interface parity with
// FileStore, so `audit verify` works on postgres too).
func (s *SQLStore) AuditEvents() ([]*artifactav1.AuditEvent, error) {
	var rows []auditRow
	if err := s.db.Order("seq ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*artifactav1.AuditEvent, 0, len(rows))
	for _, r := range rows {
		ev := &artifactav1.AuditEvent{}
		if err := decode([]byte(r.Data), ev); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, nil
}
