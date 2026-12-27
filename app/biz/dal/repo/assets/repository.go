package assets

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"media_app/app/biz/dal"
	asset "media_app/app/biz/domain/assets"
	"media_app/app/biz/shared/catalog"
)

type Repository struct{ db *gorm.DB }

func New(db *gorm.DB) *Repository { return &Repository{db: db} }

func (r *Repository) query(ctx context.Context) *gorm.DB {
	return dal.FromContext(ctx, r.db).WithContext(ctx)
}

// JSONB rejects some otherwise valid JSON, including escaped NUL, numbers
// outside PostgreSQL numeric range, and excessive nesting.
func profileError(err error) error {
	var dbError interface{ SQLState() string }
	if errors.As(err, &dbError) {
		switch dbError.SQLState() {
		case "22P05", "22003", "54001":
			return catalog.Fail("invalid_input", nil)
		}
	}
	return err
}

func (r *Repository) InsertAsset(ctx context.Context, owner string, a asset.Asset) error {
	result := r.query(ctx).Exec(`
        INSERT INTO catalog_assets (owner,asset_id,definition_id,name,profile,revision)
        VALUES (?, ?, ?, ?, ?::jsonb, ?)`,
		owner, a.AssetID, a.DefinitionID, a.Name, string(a.Profile), a.Revision)
	return profileError(result.Error)
}

func (r *Repository) FindAsset(ctx context.Context, owner string, id uuid.UUID) (asset.Asset, bool, error) {
	var a asset.Asset
	err := r.query(ctx).Raw(`
        SELECT asset_id, definition_id, name, profile, revision
          FROM catalog_assets
         WHERE owner = ? AND asset_id = ?`, owner, id).
		Row().Scan(&a.AssetID, &a.DefinitionID, &a.Name, &a.Profile, &a.Revision)
	if errors.Is(err, sql.ErrNoRows) {
		return asset.Asset{}, false, nil
	}
	return a, err == nil, err
}

func (r *Repository) UpdateAsset(ctx context.Context, owner string, a asset.Asset, expected int64) (bool, error) {
	result := r.query(ctx).Exec(`
        UPDATE catalog_assets SET name = ?, profile = ?::jsonb, revision = revision + 1
         WHERE owner = ? AND asset_id = ? AND definition_id = ? AND revision = ?`,
		a.Name, string(a.Profile), owner, a.AssetID, a.DefinitionID, expected)
	return result.RowsAffected == 1, profileError(result.Error)
}
