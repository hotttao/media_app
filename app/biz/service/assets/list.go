package assets

import (
	"context"
	"strings"
	"unicode/utf8"

	"media_app/app/biz/domain/discovery"
	policy "media_app/app/biz/policy/assets"
	"media_app/app/biz/shared/catalog"
)

type ListAssets struct {
	After string `json:"after,omitempty"`
	Limit *int   `json:"limit,omitempty"`
	Query string `json:"query,omitempty"`
}

type ListScopes struct {
	After string `json:"after,omitempty"`
	Limit *int   `json:"limit,omitempty"`
}

func (s *Service) ListAssets(ctx context.Context, owner string, in ListAssets) (discovery.Page, error) {
	after, size, ok := policy.Pagination(in.After, in.Limit)
	query := strings.TrimSpace(in.Query)
	if !ok || strings.ContainsRune(query, 0) || utf8.RuneCountInString(query) > 150 {
		return discovery.Page{}, catalog.Fail("invalid_input", nil)
	}
	items, err := s.repo.ListAssets(ctx, owner, query, after, size+1)
	if err != nil {
		return discovery.Page{}, err
	}
	return assetPage(items, size), nil
}

func (s *Service) ListScopes(ctx context.Context, owner string, in ListScopes) (discovery.ScopePage, error) {
	after, size, ok := policy.Pagination(in.After, in.Limit)
	if !ok {
		return discovery.ScopePage{}, catalog.Fail("invalid_input", nil)
	}
	items, err := s.repo.ListScopes(ctx, owner, after, size+1)
	if err != nil {
		return discovery.ScopePage{}, err
	}
	page := discovery.ScopePage{Items: items}
	if len(items) > size {
		page.Items = items[:size]
		page.NextAfter = page.Items[size-1].ScopeID.String()
	}
	return page, nil
}
