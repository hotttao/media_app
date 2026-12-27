package production

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"media_app/app/biz/dal"
	d "media_app/app/biz/domain/production"
	"media_app/app/biz/shared/catalog"
	"time"
)

type Store struct{ db *gorm.DB }

func New(db *gorm.DB) *Store { return &Store{db} }
func (s *Store) dbFor(ctx context.Context) *gorm.DB {
	return dal.FromContext(ctx, s.db).WithContext(ctx)
}
func (s *Store) Get(ctx context.Context, owner, id string, rev int64) (d.Project, error) {
	var p d.Project
	var raw []byte
	if uuid.Validate(id) != nil || rev < 0 {
		return p, catalog.Fail("invalid_input", nil)
	}
	q := s.dbFor(ctx).Raw("SELECT snapshot FROM catalog_projects WHERE owner=? AND project_id=?", owner, id)
	if rev != 0 {
		q = s.dbFor(ctx).Raw("SELECT snapshot FROM catalog_project_history WHERE owner=? AND project_id=? AND revision=?", owner, id, rev)
	}
	err := q.Row().Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return p, catalog.Fail("not_found", nil)
	}
	if err != nil {
		return p, err
	}
	err = json.Unmarshal(raw, &p)
	return p, err
}
func (s *Store) List(ctx context.Context, owner, kind, after string, limit int) ([]d.Summary, error) {
	out := []d.Summary{}
	rows, err := s.dbFor(ctx).Raw("SELECT project_id,revision,snapshot->>'name',kind,updated_at,status FROM catalog_projects WHERE owner=? AND kind=? AND project_id < COALESCE(NULLIF(?,'')::uuid,'ffffffff-ffff-ffff-ffff-ffffffffffff'::uuid) ORDER BY project_id DESC LIMIT ?", owner, kind, after, limit).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p d.Summary
		if err = rows.Scan(&p.ID, &p.Revision, &p.Name, &p.Kind, &p.Updated, &p.Status); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
func (s *Store) Save(ctx context.Context, owner string, p d.Project) (d.Project, error) {
	err := s.dbFor(ctx).Transaction(func(tx *gorm.DB) error {
		p.Updated = time.Now().UTC()
		if p.ID == "" {
			id, err := uuid.NewV7()
			if err != nil {
				return err
			}
			p.ID = id.String()
			p.Created = p.Updated
		}
		prev := p.Revision
		p.Revision++
		raw, err := json.Marshal(p)
		if err != nil {
			return err
		}
		if len(raw) > 512<<10 {
			return catalog.Fail("project_too_large", nil)
		}
		if prev == 0 {
			err = tx.Exec("INSERT INTO catalog_projects(owner,project_id,kind,revision,status,snapshot) VALUES(?,?,?,?,?,?::jsonb)", owner, p.ID, p.Kind, p.Revision, p.Status, string(raw)).Error
		} else {
			res := tx.Exec("UPDATE catalog_projects SET revision=?,status=?,snapshot=?::jsonb,updated_at=now(),due=now() WHERE owner=? AND project_id=? AND revision=?", p.Revision, p.Status, string(raw), owner, p.ID, prev)
			err = res.Error
			if err == nil && res.RowsAffected != 1 {
				return catalog.Fail("revision_conflict", nil)
			}
		}
		if err != nil {
			return err
		}
		return tx.Exec("INSERT INTO catalog_project_history(owner,project_id,revision,snapshot) VALUES(?,?,?,?::jsonb)", owner, p.ID, p.Revision, string(raw)).Error
	})
	return p, err
}

// A claim never spans the upstream call. Crash recovery uses the previously committed
// operation key and a revision guard, even when a second instance resumes the run.
func (s *Store) Claim(ctx context.Context) (string, d.Project, error) {
	var owner string
	var p d.Project
	var raw []byte
	err := s.dbFor(ctx).Raw(`WITH claim AS (SELECT owner,project_id FROM catalog_projects
 WHERE status IN ('approved','processing','cancelling','registering') AND due<=now()
 ORDER BY due FOR UPDATE SKIP LOCKED LIMIT 1)
 UPDATE catalog_projects p SET due=now()+interval '45 seconds' FROM claim c WHERE (c.owner,c.project_id)=(p.owner,p.project_id)
 RETURNING p.owner,p.snapshot`).Row().Scan(&owner, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", p, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &p)
	}
	return owner, p, err
}
func (s *Store) Delay(ctx context.Context, owner string, p d.Project) error {
	return s.dbFor(ctx).Exec("UPDATE catalog_projects SET due=now()+interval '1 second' WHERE owner=? AND project_id=? AND revision=?", owner, p.ID, p.Revision).Error
}
