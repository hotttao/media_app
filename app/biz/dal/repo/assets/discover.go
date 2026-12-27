package assets

import (
	"context"
	"encoding/json"
	"github.com/lib/pq"
	d "media_app/app/biz/domain/discovery"
)

func (r *Repository) DiscoveryEpoch(ctx context.Context, owner string) (int64, error) {
	var epoch int64
	err := r.query(ctx).Raw("SELECT COALESCE((SELECT epoch FROM catalog_discovery_epochs WHERE owner=?),0)", owner).Row().Scan(&epoch)
	return epoch, err
}
func (r *Repository) StartTargets(ctx context.Context, owner string, ids []string) ([]d.Target, error) {
	var rows []d.Target
	err := r.query(ctx).Raw(`SELECT 'scope' AS kind,scope_id AS id,1 AS rank,name AS label,true AS expand
 FROM catalog_scopes WHERE owner=? AND scope_id=ANY(?::uuid[]) AND enabled ORDER BY scope_id`, owner, pq.Array(ids)).Scan(&rows).Error
	return rows, err
}

// Expand one bounded frontier at a time, never walking down through an ancestor.
func (r *Repository) NextTargets(ctx context.Context, owner, purpose string, frontier []d.Target, limit int) ([]d.Target, error) {
	raw, err := json.Marshal(frontier)
	if err != nil {
		return nil, err
	}
	var rows []d.Target
	err = r.query(ctx).Raw(`WITH f AS (
 SELECT * FROM jsonb_to_recordset(?::jsonb) AS t(kind text,id uuid,rank int,expand boolean)
 ), links AS (
 SELECT 'scope' AS kind,s.scope_id AS id,2 AS rank,s.name AS label,true AS expand
 FROM f JOIN catalog_borrows b ON f.kind='scope' AND b.owner=? AND b.source_id=f.id AND b.purpose=?
 JOIN catalog_scopes s ON s.owner=b.owner AND s.scope_id=b.scope_id AND s.enabled
 UNION ALL
 SELECT 'category',c.category_id,f.rank,c.name,m.coverage='subtree'
 FROM f JOIN catalog_scope_categories m ON f.kind='scope' AND m.owner=? AND m.scope_id=f.id
 JOIN catalog_categories c ON c.owner=m.owner AND c.category_id=m.category_id
 UNION ALL
 SELECT 'category',c.category_id,f.rank,c.name,true
 FROM f JOIN catalog_categories c ON f.kind='category' AND f.expand AND c.owner=? AND c.parent_id=f.id
 UNION ALL
 SELECT 'category',p.category_id,3,p.name,false
 FROM f JOIN catalog_categories c ON f.kind='category' AND c.owner=? AND c.category_id=f.id
 JOIN catalog_categories p ON p.owner=c.owner AND p.category_id=c.parent_id
 ) SELECT kind,id,min(rank) AS rank,label,bool_or(expand) AS expand FROM links
 GROUP BY kind,id,label ORDER BY min(rank),kind,id LIMIT ?`, string(raw), owner, purpose, owner, owner, owner, limit).Scan(&rows).Error
	return rows, err
}

// Filter and group before pagination. Negative rules are evaluated across all
// matching targets, including direct memberships. A truncated graph must not
// silently skip a potentially applicable exclusion.
func (r *Repository) Discover(ctx context.Context, owner, purpose string, scopes []string, targets []d.Target, offset, limit int, truncated bool) ([]d.Candidate, error) {
	raw, err := json.Marshal(targets)
	if err != nil {
		return nil, err
	}
	rows, err := r.query(ctx).Raw(`WITH targets AS (
 SELECT * FROM jsonb_to_recordset(?::jsonb) AS t(kind text,id uuid,rank int,label text)
 ), rules AS (
 SELECT s.subject_kind,s.subject_id,s.version,s.name,r.effect,t.rank,t.kind,t.label,t.id
 FROM catalog_applicability r JOIN catalog_subjects s USING(owner,id)
 LEFT JOIN targets t ON t.kind=r.target_kind AND t.id=r.target_id
 WHERE r.owner=? AND r.purpose=? AND (r.within_scope IS NULL OR r.within_scope=ANY(?::uuid[]))
 ), hits AS (
 SELECT 'asset' AS subject_kind,m.asset_id AS subject_id,NULL::uuid AS version,'' AS name,t.rank,
 (CASE WHEN t.rank=2 THEN '借用 · ' ELSE '成员 · ' END)||t.label||' ('||t.id||')' AS reason
 FROM targets t JOIN catalog_memberships m ON t.kind='scope' AND m.owner=? AND m.scope_id=t.id
 UNION ALL
 SELECT subject_kind,subject_id,version,name,rank,
 (CASE rank WHEN 0 THEN '实例 · ' WHEN 2 THEN '借用 · ' WHEN 3 THEN '通用 · ' ELSE '适用 · ' END)||label||' ('||id||')'
 FROM rules WHERE effect<>'exclude' AND (rank<3 OR (rank=3 AND effect='general'))
 ), blocked AS (
 SELECT subject_kind,subject_id,version FROM rules GROUP BY subject_kind,subject_id,version
 HAVING bool_or(effect='exclude' AND (rank IS NOT NULL OR ?))
 OR (bool_or(effect='exclusive') AND NOT bool_or(effect='exclusive' AND rank IS NOT NULL))
 ), grouped AS (
 SELECT h.subject_kind,h.subject_id,h.version,max(h.name) AS name,min(h.rank) AS rank,array_agg(DISTINCT h.reason ORDER BY h.reason) AS reasons
 FROM hits h WHERE NOT EXISTS(
 SELECT 1 FROM blocked b WHERE b.subject_kind=h.subject_kind AND b.subject_id=h.subject_id AND b.version IS NOT DISTINCT FROM h.version)
 GROUP BY h.subject_kind,h.subject_id,h.version
 )
 SELECT g.subject_kind,g.subject_id,COALESCE(g.version::text,''),COALESCE(a.name,g.name),COALESCE(a.definition_id::text,''),g.rank,g.reasons::text
 FROM grouped g LEFT JOIN catalog_assets a ON g.subject_kind='asset' AND a.owner=? AND a.asset_id=g.subject_id
 ORDER BY g.rank,g.subject_kind,g.subject_id,g.version LIMIT ? OFFSET ?`, string(raw), owner, purpose, pq.Array(scopes), owner, truncated, owner, limit, offset).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []d.Candidate{}
	for rows.Next() {
		var item d.Candidate
		var reasons pq.StringArray
		if err := rows.Scan(&item.SubjectKind, &item.SubjectID, &item.Version, &item.Name, &item.DefinitionID, &item.Rank, &reasons); err != nil {
			return nil, err
		}
		item.Reasons = reasons
		item.Verification = "pending"
		items = append(items, item)
	}
	return items, rows.Err()
}
