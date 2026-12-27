package assets

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/lib/pq"
	d "media_app/app/biz/domain/discovery"
	"media_app/app/biz/shared/catalog"
)

func (r *Repository) Categories(ctx context.Context, owner, after string, limit int) ([]d.Category, error) {
	items := []d.Category{}
	err := r.query(ctx).Raw(`SELECT c.category_id,c.name,c.taxonomy,COALESCE(c.parent_id::text,'') AS parent_id,t.revision
 FROM catalog_categories c JOIN catalog_taxonomies t USING(owner,taxonomy)
 WHERE c.owner=? AND category_id>? ORDER BY category_id LIMIT ?`, owner, after, limit).Scan(&items).Error
	return items, err
}

func (r *Repository) SaveCategory(ctx context.Context, owner string, c d.Category) (d.Category, error) {
	db := r.query(ctx)
	if c.ParentID != "" {
		var exists, cycle bool
		err := db.Raw(`WITH RECURSIVE chain AS (
 SELECT category_id,parent_id FROM catalog_categories WHERE owner=? AND taxonomy=? AND category_id=?
 UNION SELECT a.category_id,a.parent_id FROM chain JOIN catalog_categories a ON a.category_id=chain.parent_id AND a.owner=?)
 SELECT count(*)>0,COALESCE(bool_or(category_id=NULLIF(?,'')::uuid),false) FROM chain`, owner, c.Taxonomy, c.ParentID, owner, c.CategoryID).Row().Scan(&exists, &cycle)
		if err != nil {
			return c, err
		}
		if !exists {
			return c, catalog.Fail("not_found", nil)
		}
		if cycle {
			return c, catalog.Fail("category_cycle", nil)
		}
	}
	var revision int64
	if err := db.Raw(`SELECT COALESCE((SELECT revision FROM catalog_taxonomies WHERE owner=? AND taxonomy=?),0)`, owner, c.Taxonomy).Row().Scan(&revision); err != nil {
		return c, err
	}
	if c.Revision != revision {
		return c, catalog.Fail("revision_conflict", nil)
	}
	c.Revision++
	if err := db.Exec(`INSERT INTO catalog_taxonomies(owner,taxonomy,revision) VALUES(?,?,?)
 ON CONFLICT(owner,taxonomy) DO UPDATE SET revision=EXCLUDED.revision`, owner, c.Taxonomy, c.Revision).Error; err != nil {
		return c, err
	}
	if c.CategoryID == "" {
		c.CategoryID = uuid.NewString()
		return c, db.Exec(`INSERT INTO catalog_categories(owner,taxonomy,category_id,name,parent_id) VALUES(?,?,?,?,NULLIF(?,'')::uuid)`, owner, c.Taxonomy, c.CategoryID, c.Name, c.ParentID).Error
	}
	res := db.Exec(`UPDATE catalog_categories SET name=?,parent_id=NULLIF(?,'')::uuid WHERE owner=? AND taxonomy=? AND category_id=?`, c.Name, c.ParentID, owner, c.Taxonomy, c.CategoryID)
	if res.Error == nil && res.RowsAffected == 0 {
		return c, catalog.Fail("not_found", nil)
	}
	return c, res.Error
}

func (r *Repository) ScopeRules(ctx context.Context, owner, after string, limit int) ([]d.ScopeRules, error) {
	rows, err := r.query(ctx).Raw(`SELECT s.scope_id,name,enabled,revision,
 COALESCE((SELECT jsonb_agg(jsonb_build_object('category_id',category_id,'coverage',coverage) ORDER BY category_id)
 FROM catalog_scope_categories m WHERE m.owner=s.owner AND m.scope_id=s.scope_id),'[]'),
 COALESCE((SELECT jsonb_agg(jsonb_build_object('scope_id',scope_id,'purpose',purpose) ORDER BY purpose,scope_id)
 FROM catalog_borrows b WHERE b.owner=s.owner AND b.source_id=s.scope_id),'[]')
 FROM catalog_scopes s WHERE owner=? AND scope_id>? ORDER BY scope_id LIMIT ?`, owner, after, limit).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []d.ScopeRules{}
	for rows.Next() {
		var a, b []byte
		var item d.ScopeRules
		if err := rows.Scan(&item.ScopeID, &item.Name, &item.Enabled, &item.Revision, &a, &b); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(a, &item.Categories); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(b, &item.Borrows); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *Repository) CheckTargets(ctx context.Context, owner string, ids map[string][]string) error {
	tables := map[string]string{"category": "SELECT category_id FROM catalog_categories WHERE owner=? AND category_id=ANY(?::uuid[])", "asset": "SELECT asset_id FROM catalog_assets WHERE owner=? AND asset_id=ANY(?::uuid[])", "scope": "SELECT scope_id FROM catalog_scopes WHERE owner=? AND scope_id=ANY(?::uuid[])"}
	for k, list := range ids {
		var count int
		if err := r.query(ctx).Raw("SELECT count(*) FROM ("+tables[k]+") refs", owner, pq.Array(list)).Row().Scan(&count); err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, id := range list {
			seen[id] = true
		}
		if count != len(seen) {
			return catalog.Fail("not_found", nil)
		}
	}
	return nil
}

func (r *Repository) SaveScopeRules(ctx context.Context, owner string, a d.ScopeRules) (d.ScopeRules, error) {
	db := r.query(ctx)
	err := db.Raw(`UPDATE catalog_scopes SET revision=revision+1,enabled=? WHERE owner=? AND scope_id=? AND revision=? RETURNING revision,name`, a.Enabled, owner, a.ScopeID, a.Revision).Row().Scan(&a.Revision, &a.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return a, catalog.Fail("revision_conflict", nil)
	}
	if err != nil {
		return a, err
	}
	if err := db.Exec("DELETE FROM catalog_scope_categories WHERE owner=? AND scope_id=?", owner, a.ScopeID).Error; err != nil {
		return a, err
	}
	if err := db.Exec("DELETE FROM catalog_borrows WHERE owner=? AND source_id=?", owner, a.ScopeID).Error; err != nil {
		return a, err
	}
	for _, v := range a.Categories {
		if err := db.Exec("INSERT INTO catalog_scope_categories(owner,scope_id,category_id,coverage) VALUES(?,?,?,?)", owner, a.ScopeID, v.CategoryID, v.Coverage).Error; err != nil {
			return a, err
		}
	}
	for _, v := range a.Borrows {
		if err := db.Exec("INSERT INTO catalog_borrows(owner,source_id,scope_id,purpose) VALUES(?,?,?,?)", owner, a.ScopeID, v.ScopeID, v.Purpose).Error; err != nil {
			return a, err
		}
	}
	return a, nil
}

func (r *Repository) Applicabilities(ctx context.Context, owner, after string, limit int) ([]d.Applicability, error) {
	rows, err := r.query(ctx).Raw(`SELECT s.id,s.subject_kind,s.subject_id,COALESCE(s.version::text,''),COALESCE(a.name,s.name),s.revision,
 COALESCE((SELECT jsonb_agg(to_jsonb(r)-'owner'-'id' ORDER BY target_id,purpose,effect)
 FROM catalog_applicability r WHERE r.owner=s.owner AND r.id=s.id),'[]')
 FROM catalog_subjects s LEFT JOIN catalog_assets a ON a.owner=s.owner AND a.asset_id=s.subject_id AND s.subject_kind='asset'
 WHERE s.owner=? AND s.id>? ORDER BY s.id LIMIT ?`, owner, after, limit).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []d.Applicability{}
	for rows.Next() {
		var rules []byte
		var a d.Applicability
		if err := rows.Scan(&a.ID, &a.SubjectKind, &a.SubjectID, &a.Version, &a.Name, &a.Revision, &rules); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(rules, &a.Rules); err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

func (r *Repository) SaveApplicability(ctx context.Context, owner string, a d.Applicability) (d.Applicability, error) {
	db := r.query(ctx)
	var err error
	if a.Revision == 0 {
		err = db.Raw(`INSERT INTO catalog_subjects(owner,id,subject_kind,subject_id,version,name,revision)
 VALUES(?,?,?,?,NULLIF(?,'')::uuid,?,1) ON CONFLICT DO NOTHING RETURNING id,revision`, owner, uuid.New(), a.SubjectKind, a.SubjectID, a.Version, a.Name).Row().Scan(&a.ID, &a.Revision)
	} else {
		err = db.Raw(`UPDATE catalog_subjects SET name=?,revision=revision+1 WHERE owner=? AND subject_kind=? AND subject_id=? AND version IS NOT DISTINCT FROM NULLIF(?,'')::uuid AND revision=? RETURNING id,revision`, a.Name, owner, a.SubjectKind, a.SubjectID, a.Version, a.Revision).Row().Scan(&a.ID, &a.Revision)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return a, catalog.Fail("revision_conflict", nil)
	}
	if err != nil {
		return a, err
	}
	if err := db.Exec("DELETE FROM catalog_applicability WHERE owner=? AND id=?", owner, a.ID).Error; err != nil {
		return a, err
	}
	for _, v := range a.Rules {
		if err := db.Exec(`INSERT INTO catalog_applicability(owner,id,within_scope,target_kind,target_id,purpose,effect)
 VALUES(?,?,NULLIF(?,'')::uuid,?,?,?,?)`, owner, a.ID, v.WithinScope, v.TargetKind, v.TargetID, v.Purpose, v.Effect).Error; err != nil {
			return a, err
		}
	}
	return a, nil
}
