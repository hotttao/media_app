package assets

import (
	"context"

	"github.com/google/uuid"

	"media_app/app/biz/domain/discovery"
	policy "media_app/app/biz/policy/assets"
	"media_app/app/biz/shared/catalog"
)

type CreateScope struct {
	Name string `json:"name"`
}

type Membership struct {
	AssetID string `json:"asset_id"`
	ScopeID string `json:"scope_id"`
}

type SearchAssets struct {
	ScopeIDs []string `json:"scope_ids"`
	After    string   `json:"after,omitempty"`
	Limit    *int     `json:"limit,omitempty"`
}

func (s *Service) CreateScope(ctx context.Context, owner string, in CreateScope) (discovery.Scope, error) {
	name, ok := policy.Name(in.Name)
	if !ok {
		return discovery.Scope{}, catalog.Fail("invalid_input", nil)
	}
	return s.repo.EnsureScope(ctx, owner, discovery.Scope{ScopeID: uuid.New(), Name: name})
}

func (s *Service) Attach(ctx context.Context, owner string, in Membership) (discovery.Membership, error) {
	return s.setMembership(ctx, owner, in, true)
}

func (s *Service) Detach(ctx context.Context, owner string, in Membership) (discovery.Membership, error) {
	return s.setMembership(ctx, owner, in, false)
}

func (s *Service) setMembership(ctx context.Context, owner string, in Membership, attached bool) (discovery.Membership, error) {
	assetID, validAsset := policy.ID(in.AssetID)
	scopeID, validScope := policy.ID(in.ScopeID)
	if !validAsset || !validScope {
		return discovery.Membership{}, catalog.Fail("invalid_input", nil)
	}
	allowed, err := s.repo.OwnsPair(ctx, owner, assetID, scopeID)
	if err != nil {
		return discovery.Membership{}, err
	}
	if !allowed {
		return discovery.Membership{}, catalog.Fail("not_found", nil)
	}
	m := discovery.Membership{AssetID: assetID, ScopeID: scopeID, Attached: attached}
	return m, s.repo.SetMembership(ctx, owner, m)
}

func (s *Service) Search(ctx context.Context, owner string, in SearchAssets) (discovery.Page, error) {
	scopes, validIDs := policy.ScopeIDs(in.ScopeIDs)
	after, size, validPage := policy.Pagination(in.After, in.Limit)
	if !validIDs || !validPage {
		return discovery.Page{}, catalog.Fail("invalid_input", nil)
	}
	allowed, err := s.repo.OwnsScopes(ctx, owner, scopes)
	if err != nil {
		return discovery.Page{}, err
	}
	if !allowed {
		return discovery.Page{}, catalog.Fail("not_found", nil)
	}
	// Ask for one more distinct asset to avoid advertising a spurious next
	// page when the final page is exactly full.
	items, err := s.repo.Candidates(ctx, owner, scopes, after, size+1)
	if err != nil {
		return discovery.Page{}, err
	}
	return assetPage(items, size), nil
}

func assetPage(items []discovery.CandidateSummary, size int) discovery.Page {
	page := discovery.Page{Items: items}
	if len(items) > size {
		page.Items = items[:size]
		page.NextAfter = page.Items[size-1].AssetID.String()
	}
	return page
}
