package assets

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	asset "media_app/app/biz/domain/assets"
	"media_app/app/biz/domain/discovery"
	"media_app/app/biz/shared/catalog"
)

func checkFailure(t *testing.T, err error, code string) {
	t.Helper()
	var failure *catalog.Failure
	if !errors.As(err, &failure) || failure.Code != code || failure.Details != nil {
		t.Fatalf("want %q with no details, got %#v", code, err)
	}
}

type assetStore struct {
	Repository
	current  asset.Asset
	owner    string
	loseRace bool
}

func (r *assetStore) InsertAsset(_ context.Context, owner string, a asset.Asset) error {
	r.owner, r.current = owner, a
	return nil
}

func (r *assetStore) FindAsset(_ context.Context, owner string, id uuid.UUID) (asset.Asset, bool, error) {
	if r.owner != owner || r.current.AssetID != id {
		return asset.Asset{}, false, nil
	}
	return r.current, true, nil
}

func (r *assetStore) UpdateAsset(_ context.Context, owner string, a asset.Asset, expected int64) (bool, error) {
	if r.loseRace || owner != r.owner || expected != r.current.Revision {
		return false, nil
	}
	r.current = a
	return true, nil
}

func TestSaveAssetGuards(t *testing.T) {
	ctx := t.Context()
	repo := &assetStore{}
	s := New(repo)
	in := SaveAsset{DefinitionID: uuid.NewString(), Name: " 汽水 ", Profile: map[string]any{"sku": json.Number("9007199254740993")}}
	created, err := s.Save(ctx, "alice", in)
	if err != nil || created.Revision != 1 || created.Name != "汽水" || created.AssetID == uuid.Nil || string(created.Profile) != `{"sku":9007199254740993}` {
		t.Fatalf("bad creation: %+v %v", created, err)
	}
	in.AssetID = new(created.AssetID.String())
	_, err = s.Save(ctx, "alice", in)
	checkFailure(t, err, "invalid_input")
	in.ExpectedRevision = new(int64(1))
	in.Name = "无糖汽水"
	_, err = s.Save(ctx, "bob", in)
	checkFailure(t, err, "not_found")
	changedDefinition := in
	changedDefinition.DefinitionID = uuid.NewString()
	_, err = s.Save(ctx, "alice", changedDefinition)
	checkFailure(t, err, "invalid_input")

	updated, err := s.Save(ctx, "alice", in)
	if err != nil || updated.Revision != 2 || updated.AssetID != created.AssetID || updated.Name != in.Name {
		t.Fatalf("bad update: %+v %v", updated, err)
	}
	_, err = s.Save(ctx, "alice", in)
	checkFailure(t, err, "revision_conflict")
	in.ExpectedRevision = new(int64(2))
	repo.loseRace = true
	_, err = s.Save(ctx, "alice", in)
	checkFailure(t, err, "revision_conflict")
	if repo.current.Revision != 2 {
		t.Fatalf("stale update changed revision to %d", repo.current.Revision)
	}
}

type scopeStore struct {
	Repository
	scopes     []string
	items      []discovery.CandidateSummary
	membership discovery.Membership
}

func (r *scopeStore) OwnsPair(_ context.Context, owner string, _ uuid.UUID, scope uuid.UUID) (bool, error) {
	return owner == "alice" && slices.Contains(r.scopes, scope.String()), nil
}

func (r *scopeStore) SetMembership(_ context.Context, _ string, m discovery.Membership) error {
	r.membership = m
	return nil
}

func (r *scopeStore) OwnsScopes(_ context.Context, owner string, scopes []string) (bool, error) {
	return owner == "alice" && slices.Equal(scopes, r.scopes), nil
}

func (r *scopeStore) Candidates(_ context.Context, owner string, scopes []string, after uuid.UUID, limit int) ([]discovery.CandidateSummary, error) {
	if owner != "alice" || !slices.Equal(scopes, r.scopes) || limit != 2 {
		return nil, errors.New("unexpected candidate query")
	}
	if after == uuid.Nil {
		return r.items, nil
	}
	if after != r.items[0].AssetID {
		return nil, errors.New("unexpected cursor")
	}
	return r.items[1:], nil
}

func TestMembershipAuthorization(t *testing.T) {
	scope := uuid.NewString()
	repo := &scopeStore{scopes: []string{scope}}
	s := New(repo)
	in := Membership{AssetID: uuid.NewString(), ScopeID: scope}
	_, err := s.Attach(t.Context(), "bob", in)
	checkFailure(t, err, "not_found")
	if repo.membership.AssetID != uuid.Nil {
		t.Fatal("unauthorized attachment")
	}
	m, err := s.Attach(t.Context(), "alice", in)
	if err != nil || !m.Attached || repo.membership != m || m.ScopeID.String() != scope {
		t.Fatalf("bad attachment: %+v %v", m, err)
	}
	_, err = s.Detach(t.Context(), "bob", in)
	checkFailure(t, err, "not_found")
	if repo.membership != m {
		t.Fatal("unauthorized detachment")
	}
	m, err = s.Detach(t.Context(), "alice", in)
	if err != nil || m.Attached || repo.membership != m || m.AssetID.String() != in.AssetID {
		t.Fatalf("bad detachment: %+v %v", m, err)
	}
}

func TestSearchScopeVisibilityAndPageBoundary(t *testing.T) {
	a, b := uuid.NewString(), uuid.NewString()
	repo := &scopeStore{scopes: []string{a, b}, items: []discovery.CandidateSummary{
		{AssetID: uuid.MustParse("00000000-0000-0000-0000-000000000001"), ScopeIDs: []string{a, b}},
		{AssetID: uuid.MustParse("00000000-0000-0000-0000-000000000002"), ScopeIDs: []string{b}},
	}}
	s := New(repo)
	in := SearchAssets{ScopeIDs: []string{a, b, uuid.NewString()}, Limit: new(1)}
	_, err := s.Search(t.Context(), "alice", in)
	checkFailure(t, err, "not_found")
	in.ScopeIDs = []string{a, b, a}
	_, err = s.Search(t.Context(), "bob", in)
	checkFailure(t, err, "not_found")
	page, err := s.Search(t.Context(), "alice", in)
	if err != nil || len(page.Items) != 1 || !slices.Equal(page.Items[0].ScopeIDs, repo.scopes) || page.NextAfter != repo.items[0].AssetID.String() {
		t.Fatalf("bad page: %+v %v", page, err)
	}
	in.After = page.NextAfter
	page, err = s.Search(t.Context(), "alice", in)
	if err != nil || len(page.Items) != 1 || page.Items[0].AssetID != repo.items[1].AssetID || page.NextAfter != "" {
		t.Fatalf("bad final page: %+v %v", page, err)
	}
}
