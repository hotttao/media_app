package assets

import (
	"context"
	"database/sql"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"media_app/app/biz/domain/discovery"
)

func (r *Repository) EnsureScope(ctx context.Context, owner string, scope discovery.Scope) (discovery.Scope, error) {
	db := r.query(ctx)
	result := db.Exec(`
        INSERT INTO catalog_scopes (owner,scope_id,name)
        VALUES (?, ?, ?) ON CONFLICT (owner,name) DO NOTHING`,
		owner, scope.ScopeID, scope.Name)
	if result.Error != nil || result.RowsAffected == 1 {
		return scope, result.Error
	}
	err := db.Raw(`SELECT scope_id FROM catalog_scopes WHERE owner = ? AND name = ?`,
		owner, scope.Name).Row().Scan(&scope.ScopeID)
	return scope, err
}

func (r *Repository) OwnsPair(ctx context.Context, owner string, assetID, scopeID uuid.UUID) (bool, error) {
	var allowed bool
	err := r.query(ctx).Raw(`
        SELECT EXISTS (
            SELECT 1 FROM catalog_assets a JOIN catalog_scopes s USING (owner)
             WHERE a.owner = ? AND a.asset_id = ? AND s.scope_id = ?
        )`, owner, assetID, scopeID).Row().Scan(&allowed)
	return allowed, err
}

func (r *Repository) SetMembership(ctx context.Context, owner string, m discovery.Membership) error {
	db := r.query(ctx)
	if m.Attached {
		return db.Exec(`
            INSERT INTO catalog_memberships (owner,scope_id,asset_id)
            VALUES (?, ?, ?) ON CONFLICT (owner,scope_id,asset_id) DO NOTHING`,
			owner, m.ScopeID, m.AssetID).Error
	}
	return db.Exec(`
        DELETE FROM catalog_memberships WHERE owner = ? AND scope_id = ? AND asset_id = ?`,
		owner, m.ScopeID, m.AssetID).Error
}

func (r *Repository) OwnsScopes(ctx context.Context, owner string, scopes []string) (bool, error) {
	var count int
	err := r.query(ctx).Raw(`
        SELECT count(*) FROM catalog_scopes WHERE owner = ? AND scope_id = ANY(?::uuid[])`,
		owner, pq.Array(scopes)).Row().Scan(&count)
	return count == len(scopes), err
}

func (r *Repository) Candidates(ctx context.Context, owner string, scopes []string, after uuid.UUID, limit int) ([]discovery.CandidateSummary, error) {
	// Group before LIMIT. The membership key guarantees unique hit reasons,
	// and both the foreign key and the join include the authenticated owner.
	rows, err := r.query(ctx).Raw(`
        SELECT a.asset_id, a.name, a.definition_id, hits.scope_ids, ''
          FROM (
              SELECT owner, asset_id, array_agg(scope_id ORDER BY scope_id)::text AS scope_ids
                FROM catalog_memberships
               WHERE owner = ? AND scope_id = ANY(?::uuid[]) AND asset_id > ?
               GROUP BY owner, asset_id
               ORDER BY asset_id
               LIMIT ?
          ) hits
          JOIN catalog_assets a USING (owner,asset_id)
         ORDER BY a.asset_id`, owner, pq.Array(scopes), after, limit).Rows()
	if err != nil {
		return nil, err
	}
	return scanCandidates(rows, limit)
}

func scanCandidates(rows *sql.Rows, limit int) ([]discovery.CandidateSummary, error) {
	defer rows.Close()
	items := make([]discovery.CandidateSummary, 0, limit)
	for rows.Next() {
		var item discovery.CandidateSummary
		var hitScopes pq.StringArray
		if err := rows.Scan(&item.AssetID, &item.Name, &item.DefinitionID, &hitScopes, &item.CoverID); err != nil {
			return nil, err
		}
		item.ScopeIDs = hitScopes
		items = append(items, item)
	}
	return items, rows.Err()
}
