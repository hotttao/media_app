package assets

import (
	"context"

	"github.com/google/uuid"

	"media_app/app/biz/domain/discovery"
)

// Start with visible assets, including those with no memberships. ARRAY
// produces {} for an empty result. strpos treats '%' and '_' literally.
func (r *Repository) ListAssets(ctx context.Context, owner, query string, after uuid.UUID, limit int) ([]discovery.CandidateSummary, error) {
	rows, err := r.query(ctx).Raw(`
        SELECT a.asset_id, a.name, a.definition_id,
               ARRAY(SELECT m.scope_id FROM catalog_memberships m
                      WHERE m.owner = a.owner AND m.asset_id = a.asset_id
                      ORDER BY m.scope_id)::text,
               COALESCE((SELECT resource_id::text FROM catalog_asset_resources u WHERE u.owner=a.owner
               AND u.asset_id=a.asset_id AND role='main' AND ordinal=0 ORDER BY revision DESC LIMIT 1),'')
          FROM catalog_assets a
         WHERE a.owner = ? AND a.asset_id > ? AND strpos(lower(a.name),lower(?)) > 0
         ORDER BY a.asset_id
         LIMIT ?`, owner, after, query, limit).Rows()
	if err != nil {
		return nil, err
	}
	return scanCandidates(rows, limit)
}

func (r *Repository) ListScopes(ctx context.Context, owner string, after uuid.UUID, limit int) ([]discovery.Scope, error) {
	rows, err := r.query(ctx).Raw(`
        SELECT scope_id, name FROM catalog_scopes
         WHERE owner = ? AND scope_id > ?
         ORDER BY scope_id LIMIT ?`, owner, after, limit).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]discovery.Scope, 0, limit)
	for rows.Next() {
		var scope discovery.Scope
		if err := rows.Scan(&scope.ScopeID, &scope.Name); err != nil {
			return nil, err
		}
		items = append(items, scope)
	}
	return items, rows.Err()
}
