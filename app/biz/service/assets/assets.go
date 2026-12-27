package assets

import (
	"context"

	"github.com/google/uuid"

	asset "media_app/app/biz/domain/assets"
	"media_app/app/biz/domain/discovery"
	policy "media_app/app/biz/policy/assets"
	"media_app/app/biz/shared/catalog"
)

// Every operation runs in the caller's transaction. The owner comes only
// from authentication, independently of any scope or workspace identifier.
type Repository interface {
	ListAssets(context.Context, string, string, uuid.UUID, int) ([]discovery.CandidateSummary, error)
	ListScopes(context.Context, string, uuid.UUID, int) ([]discovery.Scope, error)
	InsertAsset(context.Context, string, asset.Asset) error
	FindAsset(context.Context, string, uuid.UUID) (asset.Asset, bool, error)
	UpdateAsset(context.Context, string, asset.Asset, int64) (bool, error)
	EnsureScope(context.Context, string, discovery.Scope) (discovery.Scope, error)
	OwnsPair(context.Context, string, uuid.UUID, uuid.UUID) (bool, error)
	SetMembership(context.Context, string, discovery.Membership) error
	OwnsScopes(context.Context, string, []string) (bool, error)
	Candidates(context.Context, string, []string, uuid.UUID, int) ([]discovery.CandidateSummary, error)
}

type Service struct{ repo Repository }

func New(repo Repository) *Service { return &Service{repo: repo} }

type SaveAsset struct {
	AssetID          *string        `json:"asset_id,omitempty"`
	ExpectedRevision *int64         `json:"expected_revision,omitempty"`
	DefinitionID     string         `json:"definition_id"`
	Name             string         `json:"name"`
	Profile          map[string]any `json:"profile"`
}

type GetAsset struct {
	AssetID string `json:"asset_id"`
}

func (s *Service) Save(ctx context.Context, owner string, in SaveAsset) (asset.Asset, error) {
	definition, validID := policy.ID(in.DefinitionID)
	name, validName := policy.Name(in.Name)
	profile, validProfile := policy.Profile(in.Profile)
	if !validID || !validName || !validProfile || (in.AssetID == nil) != (in.ExpectedRevision == nil) {
		return asset.Asset{}, catalog.Fail("invalid_input", nil)
	}

	if in.AssetID == nil {
		a := asset.Asset{AssetID: uuid.New(), DefinitionID: definition, Name: name, Profile: profile, Revision: 1}
		return a, s.repo.InsertAsset(ctx, owner, a)
	}

	if *in.ExpectedRevision < 1 {
		return asset.Asset{}, catalog.Fail("invalid_input", nil)
	}
	a, err := s.Get(ctx, owner, GetAsset{AssetID: *in.AssetID})
	if err != nil {
		return asset.Asset{}, err
	}
	if a.DefinitionID != definition {
		return asset.Asset{}, catalog.Fail("invalid_input", nil)
	}
	if a.Revision != *in.ExpectedRevision {
		return asset.Asset{}, catalog.Fail("revision_conflict", nil)
	}
	a.Name, a.Profile, a.Revision = name, profile, a.Revision+1
	updated, err := s.repo.UpdateAsset(ctx, owner, a, *in.ExpectedRevision)
	if err != nil {
		return asset.Asset{}, err
	}
	if !updated {
		return asset.Asset{}, catalog.Fail("revision_conflict", nil)
	}
	return a, nil
}

func (s *Service) Get(ctx context.Context, owner string, in GetAsset) (asset.Asset, error) {
	id, ok := policy.ID(in.AssetID)
	if !ok {
		return asset.Asset{}, catalog.Fail("invalid_input", nil)
	}
	a, found, err := s.repo.FindAsset(ctx, owner, id)
	if err != nil {
		return asset.Asset{}, err
	}
	if !found {
		return asset.Asset{}, catalog.Fail("not_found", nil)
	}
	return a, nil
}
