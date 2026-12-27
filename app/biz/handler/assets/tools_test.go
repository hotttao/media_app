package assets

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	asset "media_app/app/biz/domain/assets"
	"media_app/app/biz/domain/discovery"
	service "media_app/app/biz/service/assets"
	"media_app/app/biz/shared/catalog"
	"media_app/app/biz/shared/client/definitions"
)

type capture struct {
	service.Repository
	owner string
	saved asset.Asset
}

func (r *capture) InsertAsset(_ context.Context, owner string, a asset.Asset) error {
	r.owner, r.saved = owner, a
	return nil
}

func TestToolOwnerAndProfile(t *testing.T) {
	repo := &capture{}
	tools := map[string]catalog.Tool{}
	for _, tool := range Tools(repo) {
		tools[tool.Name] = tool
	}
	if len(tools) != 10 || !tools["save_asset"].Write || tools["get_asset"].Write || tools["search_assets"].Write {
		t.Fatal("unexpected tool registration")
	}
	const fields = `"definition_id":"94ce596f-33a2-43af-94b4-46515563d671","name":"汽水","profile":{"sku":9007199254740993}`
	for _, extra := range []string{`"owner":"bob"`, `"workspace_id":"bob"`} {
		_, err := tools["save_asset"].Invoke(t.Context(), "alice", []byte("{"+fields+","+extra+"}"))
		var failure *catalog.Failure
		if !errors.As(err, &failure) || failure.Code != "invalid_input" || repo.owner != "" {
			t.Fatalf("untrusted ownership input reached repository: %#v", err)
		}
	}
	result, err := tools["save_asset"].Invoke(t.Context(), "alice", []byte("{"+fields+"}"))
	if err != nil || repo.owner != "alice" || repo.saved.AssetID == uuid.Nil {
		t.Fatalf("save failed: %v", err)
	}
	raw, err := json.Marshal(result)
	if err != nil || string(raw) != `{"asset_id":"`+repo.saved.AssetID.String()+`",`+fields+`,"revision":1}` {
		t.Fatalf("unexpected save JSON: %s %v", raw, err)
	}
}

func TestSearchJSON(t *testing.T) {
	empty, err := json.Marshal(searchResult(discovery.Page{}))
	if err != nil || string(empty) != `{"items":[],"next_after":""}` {
		t.Fatalf("empty response: %s %v", empty, err)
	}
	id, def, scope := uuid.New(), uuid.New(), uuid.NewString()
	item := discovery.CandidateSummary{AssetID: id, DefinitionID: def, Name: "汽水", ScopeIDs: []string{scope}}
	raw, err := json.Marshal(searchResult(discovery.Page{Items: []discovery.CandidateSummary{item}}))
	if err != nil || string(raw) != `{"items":[{"asset_id":"`+id.String()+`","name":"汽水","definition_id":"`+def.String()+`","scope_ids":["`+scope+`"]}],"next_after":""}` {
		t.Fatalf("unexpected search JSON: %s %v", raw, err)
	}
}

func TestRemoteToolsFailClosed(t *testing.T) {
	standalone := map[string]catalog.Tool{}
	for _, tool := range Tools(nil) {
		standalone[tool.Name] = tool
	}
	list := standalone["list_asset_definitions"]
	describe := standalone["describe_asset_definition"]
	if !describe.Remote || describe.Write || !list.Remote || list.Write || standalone["save_asset"].Preflight != nil {
		t.Fatal("incorrect standalone preflight or remote flags")
	}
	for _, name := range []string{"list_assets", "list_scopes", "list_asset_definitions", "describe_asset_definition"} {
		if standalone[name].Write || standalone[name].Invoke == nil {
			t.Fatalf("expected a read-only %s tool", name)
		}
	}
	_, err := list.Invoke(t.Context(), "alice", []byte(`{}`))
	expectFailure(t, err, "workflow_unconfigured")
	for _, bad := range []string{`{"owner":"bob"}`, `{"url":"https://other"}`, `{"limit":51}`, `{"after":"bad"}`} {
		_, err = list.Invoke(t.Context(), "alice", []byte(bad))
		expectFailure(t, err, "invalid_input")
	}

	const input = `{"definition_id":"94ce596f-33a2-43af-94b4-46515563d671"}`
	_, err = describe.Invoke(t.Context(), "alice", []byte(input))
	expectFailure(t, err, "workflow_unconfigured")
	for _, bad := range []string{`{}`, `{"definition_id":"bad"}`, `{"definition_id":"00000000-0000-0000-0000-000000000000"}`,
		`{"definition_id":"94ce596f-33a2-43af-94b4-46515563d671","owner":"bob"}`} {
		_, err = describe.Invoke(t.Context(), "alice", []byte(bad))
		expectFailure(t, err, "invalid_input")
	}

	tools := map[string]catalog.Tool{}
	for _, tool := range ToolsWithDefinitions(nil, &definitions.Client{}) {
		tools[tool.Name] = tool
	}
	_, err = tools["describe_asset_definition"].Invoke(t.Context(), "alice", []byte(input))
	expectFailure(t, err, "workflow_unauthorized")
	save := tools["save_asset"]
	if !save.Write || save.Remote || save.Preflight == nil {
		t.Fatal("configured writes need an external preflight")
	}
	expectFailure(t, save.Preflight(t.Context(), "alice", []byte(`{"definition_id":"bad"}`)), "invalid_input")
	expectFailure(t, save.Preflight(t.Context(), "alice", []byte(`{"definition_id":"94ce596f-33a2-43af-94b4-46515563d671","name":"水","profile":{}}`)), "workflow_unauthorized")
}

func expectFailure(t *testing.T, err error, code string) {
	t.Helper()
	var failure *catalog.Failure
	if !errors.As(err, &failure) || failure.Code != code {
		t.Fatalf("want %s got %#v", code, err)
	}
}
