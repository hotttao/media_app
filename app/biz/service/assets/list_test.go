package assets

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"media_app/app/biz/domain/discovery"
)

type listStore struct {
	Repository
	first, second uuid.UUID
}

func (s *listStore) ListAssets(_ context.Context, owner, query string, after uuid.UUID, limit int) ([]discovery.CandidateSummary, error) {
	if owner != "alice" || query != "0%_糖" || limit != 2 {
		return nil, errors.New("wrong query or owner")
	}
	items := []discovery.CandidateSummary{
		{AssetID: s.first, ScopeIDs: []string{}},
		{AssetID: s.second, ScopeIDs: []string{s.first.String()}},
	}
	switch after {
	case uuid.Nil:
		return items, nil
	case s.first:
		return items[1:], nil
	default:
		return nil, errors.New("unexpected asset cursor")
	}
}

func (s *listStore) ListScopes(_ context.Context, owner string, after uuid.UUID, limit int) ([]discovery.Scope, error) {
	if owner != "bob" || limit != 2 {
		return nil, errors.New("wrong limit or owner")
	}
	items := []discovery.Scope{{ScopeID: s.first}, {ScopeID: s.second}}
	switch after {
	case uuid.Nil:
		return items, nil
	case s.first:
		return items[1:], nil
	default:
		return nil, errors.New("unexpected scope cursor")
	}
}

func TestListPages(t *testing.T) {
	repo := &listStore{first: uuid.MustParse("00000000-0000-0000-0000-000000000001"), second: uuid.MustParse("00000000-0000-0000-0000-000000000002")}
	svc := New(repo)
	assets := ListAssets{Query: " 0%_糖 ", Limit: new(1)}
	page, err := svc.ListAssets(t.Context(), "alice", assets)
	if err != nil || len(page.Items) != 1 || page.NextAfter != repo.first.String() || len(page.Items[0].ScopeIDs) != 0 {
		t.Fatalf("unclassified first page: %+v, %v", page, err)
	}
	assets.After = page.NextAfter
	page, err = svc.ListAssets(t.Context(), "alice", assets)
	if err != nil || len(page.Items) != 1 || page.Items[0].AssetID != repo.second || page.NextAfter != "" {
		t.Fatalf("last asset page: %+v, %v", page, err)
	}
	scopes := ListScopes{Limit: new(1)}
	list, err := svc.ListScopes(t.Context(), "bob", scopes)
	if err != nil || len(list.Items) != 1 || list.NextAfter != repo.first.String() {
		t.Fatalf("first scope page: %+v, %v", list, err)
	}
	scopes.After = list.NextAfter
	list, err = svc.ListScopes(t.Context(), "bob", scopes)
	if err != nil || len(list.Items) != 1 || list.Items[0].ScopeID != repo.second || list.NextAfter != "" {
		t.Fatalf("last scope page: %+v, %v", list, err)
	}
}

func TestInvalidListInput(t *testing.T) {
	svc := New(nil)
	for _, bad := range []ListAssets{{Query: "x\x00y"}, {Query: strings.Repeat("饮", 151)}, {After: "?"}, {Limit: new(0)}} {
		_, err := svc.ListAssets(t.Context(), "alice", bad)
		checkFailure(t, err, "invalid_input")
	}
	_, err := svc.ListScopes(t.Context(), "alice", ListScopes{Limit: new(51)})
	checkFailure(t, err, "invalid_input")
}
