package assets

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
	model "media_app/app/biz/domain/assets"
	"media_app/app/biz/shared/catalog"
)

func (r *Repository) CurrentResource(ctx context.Context, owner, assetID, role string, ordinal int) (string, error) {
	var id string
	err := r.query(ctx).Raw(`SELECT resource_id FROM catalog_asset_resources WHERE owner=? AND asset_id=? AND role=? AND ordinal=? ORDER BY revision DESC LIMIT 1`, owner, assetID, role, ordinal).Row().Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", catalog.Fail("not_found", nil)
	}
	return id, err
}

// Preflight runs outside the receipt transaction. A timeout can safely resume by key.
func (r *Repository) BeginAdmission(ctx context.Context, owner string, a model.Admission) (string, error) {
	var id, digest string
	err := r.query(ctx).Raw(`INSERT INTO catalog_admissions(owner,request_key,admission_id,digest,asset_id,expected_revision,role,ordinal,state)
 VALUES(?,?,?,?,?,?,?,?,'pending') ON CONFLICT (owner,request_key) DO UPDATE SET digest=catalog_admissions.digest
 RETURNING admission_id,digest`, owner, a.RequestKey, uuid.New(), a.Digest, a.AssetID, a.ExpectedRevision, a.Role, a.Ordinal).Row().Scan(&id, &digest)
	if err != nil {
		return "", err
	}
	if digest != a.Digest {
		return "", catalog.Fail("request_conflict", nil)
	}
	return id, nil
}

func (r *Repository) PlanRetention(ctx context.Context, owner, id, resource, job string) error {
	return r.query(ctx).Exec(`UPDATE catalog_admissions SET state='retaining',resource_id=?,job_id=NULLIF(?,'')::uuid,claim_ref=?
 WHERE owner=? AND admission_id=? AND state='pending'`, resource, job, id, owner, id).Error
}

func (r *Repository) AcceptAdmission(ctx context.Context, owner, key string) (model.ResourceUse, error) {
	db := r.query(ctx)
	var use model.ResourceUse
	var id, claim string
	err := db.Raw(`SELECT admission_id,asset_id,expected_revision,role,ordinal,resource_id,claim_ref
 FROM catalog_admissions WHERE owner=? AND request_key=? AND state='retained' FOR UPDATE`, owner, key).
		Row().Scan(&id, &use.AssetID, &use.Revision, &use.Role, &use.Ordinal, &use.ResourceID, &claim)
	if errors.Is(err, sql.ErrNoRows) {
		return use, catalog.Fail("revision_conflict", nil)
	}
	if err != nil {
		return use, err
	}
	res := db.Exec(`UPDATE catalog_assets SET revision=revision+1 WHERE owner=? AND asset_id=? AND revision=?`, owner, use.AssetID, use.Revision)
	if res.Error != nil {
		return use, res.Error
	}
	if res.RowsAffected != 1 {
		return use, catalog.Fail("revision_conflict", nil)
	}
	use.Current = true
	use.Revision++
	if err := db.Exec(`INSERT INTO catalog_asset_resources(owner,asset_id,revision,role,ordinal,resource_id,claim_ref,admission_id,job_id)
 SELECT owner,asset_id,expected_revision+1,role,ordinal,resource_id,claim_ref,admission_id,job_id FROM catalog_admissions
 WHERE owner=? AND admission_id=?`, owner, id).Error; err != nil {
		return use, err
	}
	err = db.Raw(`UPDATE catalog_admissions SET state='accepted' WHERE owner=? AND admission_id=? RETURNING COALESCE(job_id::text,'')`, owner, id).Row().Scan(&use.JobID)
	return use, err
}

func (r *Repository) Resources(ctx context.Context, owner, asset string, history bool, before int64, limit int) ([]model.ResourceUse, error) {
	var items = []model.ResourceUse{}
	err := r.query(ctx).Raw(`SELECT * FROM (
 SELECT asset_id, revision,role,ordinal,resource_id,COALESCE(job_id::text,'') AS job_id,
 revision=max(revision) OVER (PARTITION BY role,ordinal) AS current
 FROM catalog_asset_resources WHERE owner=? AND asset_id=?) uses
 WHERE (current OR ?) AND revision < ? ORDER BY revision DESC LIMIT ?`, owner, asset, history, before, limit).Scan(&items).Error
	return items, err
}

func (r *Repository) OwnsResource(ctx context.Context, owner, asset, resource string) (bool, error) {
	var ok bool
	err := r.query(ctx).Raw(`SELECT EXISTS(SELECT 1 FROM catalog_asset_resources WHERE owner=? AND asset_id=? AND resource_id=?)`, owner, asset, resource).Row().Scan(&ok)
	return ok, err
}

func (r *Repository) RecordRetention(ctx context.Context, owner, id string) error {
	return r.query(ctx).Exec("UPDATE catalog_admissions SET state='retained' WHERE owner=? AND admission_id=? AND state='retaining'", owner, id).Error
}

// A concurrent edit makes this expected revision permanently ineligible for
// acceptance. Use a short retry lease and never hold a transaction across MCP.
func (r *Repository) PendingReleases(ctx context.Context) ([]model.PendingRelease, error) {
	var items []model.PendingRelease
	err := r.query(ctx).Raw(`WITH pending AS (
 SELECT p.owner,p.admission_id FROM catalog_admissions p JOIN catalog_assets a USING(owner,asset_id)
 WHERE p.state IN ('retaining','retained') AND p.expected_revision<a.revision AND p.retry_at<=now()
 ORDER BY p.retry_at LIMIT 8 FOR UPDATE OF p SKIP LOCKED
 )
 UPDATE catalog_admissions p SET retry_at=now()+interval '90 seconds'
 FROM pending j WHERE j.owner=p.owner AND j.admission_id=p.admission_id
 RETURNING p.owner,p.admission_id,p.resource_id,p.state`).Scan(&items).Error
	return items, err
}
func (r *Repository) Released(ctx context.Context, item model.PendingRelease) error {
	return r.query(ctx).Exec(`UPDATE catalog_admissions SET state='conflict' WHERE owner=? AND admission_id=? AND state IN ('retaining','retained')`, item.Owner, item.AdmissionID).Error
}
