package discovery

import (
	"context"

	"github.com/google/uuid"
	model "media_app/app/biz/domain/assets"
	d "media_app/app/biz/domain/discovery"
	policy "media_app/app/biz/policy/assets"
	"media_app/app/biz/shared/catalog"
)

type Repository interface {
	Categories(context.Context, string, string, int) ([]d.Category, error)
	ScopeRules(context.Context, string, string, int) ([]d.ScopeRules, error)
	Applicabilities(context.Context, string, string, int) ([]d.Applicability, error)
	SaveCategory(context.Context, string, d.Category) (d.Category, error)
	SaveScopeRules(context.Context, string, d.ScopeRules) (d.ScopeRules, error)
	SaveApplicability(context.Context, string, d.Applicability) (d.Applicability, error)
	FindAsset(context.Context, string, uuid.UUID) (model.Asset, bool, error)
	CheckTargets(context.Context, string, map[string][]string) error
	DiscoveryEpoch(context.Context, string) (int64, error)
	StartTargets(context.Context, string, []string) ([]d.Target, error)
	NextTargets(context.Context, string, string, []d.Target, int) ([]d.Target, error)
	Discover(context.Context, string, string, []string, []d.Target, int, int, bool) ([]d.Candidate, error)
}
type Service struct {
	Repo     Repository
	Workflow interface {
		Call(context.Context, string, string, any, string, any) error
	}
}
type PageRequest struct {
	After string `json:"after,omitempty"`
	Limit *int   `json:"limit,omitempty"`
}
type Page[T any] struct {
	Items     []T    `json:"items"`
	NextAfter string `json:"next_after"`
}

func List[T any](load func(context.Context, string, string, int) ([]T, error), id func(T) string) func(context.Context, string, PageRequest) (Page[T], error) {
	return func(ctx context.Context, owner string, in PageRequest) (Page[T], error) {
		var p Page[T]
		after, size, ok := policy.Pagination(in.After, in.Limit)
		if !ok {
			return p, catalog.Fail("invalid_input", nil)
		}
		rows, err := load(ctx, owner, after.String(), size+1)
		if err != nil {
			return p, err
		}
		if len(rows) > size {
			p.NextAfter = id(rows[size-1])
			rows = rows[:size]
		}
		p.Items = rows
		return p, nil
	}
}

type SaveCategory struct {
	Taxonomy         string `json:"taxonomy"`
	CategoryID       string `json:"category_id,omitempty"`
	Name             string `json:"name"`
	ParentID         string `json:"parent_id,omitempty"`
	ExpectedRevision int64  `json:"expected_revision"`
}
type SaveScope struct {
	ScopeID          string      `json:"scope_id"`
	ExpectedRevision int64       `json:"expected_revision"`
	Enabled          bool        `json:"enabled"`
	Categories       []d.Mapping `json:"categories"`
	Borrows          []d.Borrow  `json:"borrows"`
}
type SaveRules struct {
	SubjectKind      string   `json:"subject_kind"`
	SubjectID        string   `json:"subject_id"`
	Version          string   `json:"version,omitempty"`
	ExpectedRevision int64    `json:"expected_revision"`
	Rules            []d.Rule `json:"rules"`
}
type Release struct {
	DefinitionID string `json:"definition_id"`
	WorkflowID   string `json:"workflow_id"`
	VersionID    string `json:"version_id"`
	Name         string `json:"name"`
	Revision     int64  `json:"revision"`
	Status       string `json:"status"`
}

func (s Service) Releases(ctx context.Context, owner string, in PageRequest) (Page[Release], error) {
	var p Page[Release]
	if _, _, ok := policy.Pagination(in.After, in.Limit); !ok {
		return p, catalog.Fail("invalid_input", nil)
	}
	err := s.Workflow.Call(ctx, owner, "list_workflow_releases", in, "", &p)
	return p, err
}

func valid(id string) bool {
	v, ok := policy.ID(id)
	return ok && v.String() == id
}
func named(a string) bool {
	v, ok := policy.Name(a)
	return ok && v == a
}

var invalid = catalog.Fail("invalid_input", nil)

func (s Service) Category(ctx context.Context, owner string, in SaveCategory) (d.Category, error) {
	if !named(in.Taxonomy) || !named(in.Name) || in.ParentID != "" && !valid(in.ParentID) || in.CategoryID != "" && !valid(in.CategoryID) || in.ExpectedRevision < 0 {
		return d.Category{}, invalid
	}
	return s.Repo.SaveCategory(ctx, owner, d.Category{Taxonomy: in.Taxonomy, CategoryID: in.CategoryID, ParentID: in.ParentID, Name: in.Name, Revision: in.ExpectedRevision})
}
func (s Service) Scope(ctx context.Context, owner string, in SaveScope) (d.ScopeRules, error) {
	var empty d.ScopeRules
	if !valid(in.ScopeID) || in.ExpectedRevision < 1 || in.Categories == nil || in.Borrows == nil || len(in.Categories)+len(in.Borrows) > 64 {
		return empty, invalid
	}
	refs := map[string][]string{"scope": {in.ScopeID}}
	seen := map[string]bool{}
	for _, m := range in.Categories {
		if !valid(m.CategoryID) || m.Coverage != "self" && m.Coverage != "subtree" || seen[m.CategoryID] {
			return empty, invalid
		}
		seen[m.CategoryID] = true
		refs["category"] = append(refs["category"], m.CategoryID)
	}
	for _, b := range in.Borrows {
		if !valid(b.ScopeID) || b.ScopeID == in.ScopeID || !named(b.Purpose) || seen[b.ScopeID+b.Purpose] {
			return empty, invalid
		}
		seen[b.ScopeID+b.Purpose] = true
		refs["scope"] = append(refs["scope"], b.ScopeID)
	}
	if err := s.Repo.CheckTargets(ctx, owner, refs); err != nil {
		return empty, err
	}
	return s.Repo.SaveScopeRules(ctx, owner, d.ScopeRules{ScopeID: in.ScopeID, Enabled: in.Enabled, Revision: in.ExpectedRevision, Categories: in.Categories, Borrows: in.Borrows})
}
func (s Service) Rules(ctx context.Context, owner string, in SaveRules) (d.Applicability, error) {
	a := d.Applicability{SubjectKind: in.SubjectKind, SubjectID: in.SubjectID, Version: in.Version, Revision: in.ExpectedRevision, Rules: in.Rules}
	if !valid(in.SubjectID) || in.ExpectedRevision < 0 || in.Rules == nil || len(in.Rules) > 64 {
		return a, invalid
	}
	refs := map[string][]string{}
	seen := map[d.Rule]bool{}
	for _, v := range in.Rules {
		if !valid(v.TargetID) || !named(v.Purpose) || seen[v] {
			return a, invalid
		}
		seen[v] = true
		if v.TargetKind != "asset" && v.TargetKind != "category" && v.TargetKind != "scope" {
			return a, invalid
		}
		switch v.Effect {
		case "exclusive":
			if v.TargetKind != "asset" {
				return a, invalid
			}
		case "general":
			if v.TargetKind != "category" {
				return a, invalid
			}
		case "include", "exclude":
		default:
			return a, invalid
		}
		refs[v.TargetKind] = append(refs[v.TargetKind], v.TargetID)
		if v.WithinScope != "" {
			if !valid(v.WithinScope) {
				return a, invalid
			}
			refs["scope"] = append(refs["scope"], v.WithinScope)
		}
	}
	if err := s.Repo.CheckTargets(ctx, owner, refs); err != nil {
		return a, err
	}
	switch in.SubjectKind {
	case "asset":
		if in.Version != "" {
			return a, invalid
		}
		asset, ok, err := s.Repo.FindAsset(ctx, owner, uuid.MustParse(in.SubjectID))
		if err != nil {
			return a, err
		}
		if !ok {
			return a, catalog.Fail("not_found", nil)
		}
		a.Name = asset.Name
	case "workflow":
		if !valid(in.Version) {
			return a, invalid
		}
		var release Release
		if err := s.Workflow.Call(ctx, owner, "get_workflow_release", map[string]string{"version_id": in.Version}, "", &release); err != nil {
			return a, err
		}
		if release.WorkflowID != in.SubjectID || release.VersionID != in.Version {
			return a, catalog.Fail("not_found", nil)
		}
		if release.Status != "published" && len(in.Rules) > 0 {
			return a, catalog.Fail("release_unavailable", nil)
		}
		a.Name = release.Name
	default:
		return a, invalid
	}
	return s.Repo.SaveApplicability(ctx, owner, a)
}
