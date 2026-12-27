package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"media_app/app/biz/dal"
	repo "media_app/app/biz/dal/repo/assets"
	"media_app/app/biz/dal/repo/receipts"
	"media_app/app/biz/handler/assets"
	"media_app/app/biz/handler/catalogmcp"
	svc "media_app/app/biz/service/assets"
	"media_app/app/biz/shared/catalog"
	"media_app/app/biz/workflow/catalogrun"
)

type gateway struct {
	definition, generated, job string
	calls, releases            int
}

func (g *gateway) Verify(_ context.Context, owner, id string) error {
	if owner != "a" || id != g.definition {
		return catalog.Fail("not_found", nil)
	}
	return nil
}
func (g *gateway) Call(_ context.Context, owner, name string, input any, key string, out any) error {
	if owner != "a" {
		return errors.New("unauthorized call")
	}
	g.calls++
	switch name {
	case "release_resource":
		g.releases++
		return json.Unmarshal([]byte(`{"released":true}`), out)
	case "import_resource":
		*out.(*svc.Resource) = svc.Resource{ResourceID: uuid.NewString(), DefinitionID: g.definition}
	case "get_resource", "retain_resource":
		id := input.(map[string]string)["resource_id"]
		r := svc.Resource{ResourceID: id, DefinitionID: g.definition}
		if id == g.generated {
			r.JobID = g.job
		}
		*out.(*svc.Resource) = r
	default:
		return errors.New("unexpected call")
	}
	return nil
}
func TestExtendedSchema(t *testing.T) {
	if _, err := catalogmcp.New("test", nil, nil, assets.ExtendedTools(repo.New(nil), &gateway{})); err != nil {
		t.Fatal(err)
	}
}

// Opt in with an isolated PostgreSQL test DSN. The schema belongs only to this run.
func TestExtendedPostgres(t *testing.T) {
	dsn := os.Getenv("ASSET_TEST_DSN")
	if dsn == "" {
		t.Skip("set ASSET_TEST_DSN to run the PostgreSQL contract test")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	pool.SetMaxOpenConns(1)
	schema := "asset_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	exec := func(sql string) {
		t.Helper()
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE SCHEMA " + schema)
	defer exec("DROP SCHEMA " + schema + " CASCADE")
	exec("SET search_path TO " + schema)
	migrate := func(dir string) {
		paths, err := filepath.Glob("migrations/00000[1-4]_*." + dir + ".sql")
		if err != nil || len(paths) != 4 {
			t.Fatal(paths, err)
		}
		if dir == "down" {
			slices.Reverse(paths)
		}
		for _, path := range paths {
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			exec(string(b))
		}
	}
	migrate("up")
	defer migrate("down")
	remote := &gateway{definition: uuid.NewString(), generated: uuid.NewString(), job: uuid.NewString()}
	ops := map[string]catalog.Tool{}
	r := repo.New(db)
	for _, op := range append(assets.Tools(r), assets.ExtendedTools(r, remote)...) {
		ops[op.Name] = op
	}
	runner := catalogrun.Runner{Tx: dal.NewTxRunner(db), Receipts: receipts.New(db)}
	type M = map[string]any
	run := func(name string, input M, key, owner, code string) M {
		t.Helper()
		op := ops[name]
		if op.Write && key == "" {
			key = uuid.NewString()
		}
		raw, _ := json.Marshal(input)
		result, err := runner.Run(t.Context(), op, owner, key, raw)
		if code != "" {
			if err == nil || err.Error() != code {
				t.Fatalf("%s want %s got %v", name, code, err)
			}
			return nil
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var m M
		if err := json.Unmarshal(result, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	call := func(name string, input M) M { t.Helper(); return run(name, input, "", "a", "") }
	a := call("save_asset", M{"name": "汽水", "definition_id": remote.definition, "profile": M{}})["asset_id"]
	b := call("save_asset", M{"name": "镜头", "definition_id": remote.definition, "profile": M{}})["asset_id"]
	x := call("create_scope", M{"name": "活动"})["scope_id"]
	y := call("create_scope", M{"name": "夏日"})["scope_id"]
	for _, scope := range []any{x, y} {
		call("attach_asset_scope", M{"scope_id": scope, "asset_id": a})
	}
	root := call("save_category", M{"taxonomy": "食品", "name": "饮料", "expected_revision": 0})["category_id"]
	child := call("save_category", M{"taxonomy": "食品", "name": "碳酸", "parent_id": root, "expected_revision": 1})["category_id"]
	run("save_category", M{"taxonomy": "食品", "name": "饮料", "category_id": root, "parent_id": child, "expected_revision": 2}, "", "a", "category_cycle")
	for _, pair := range [][]any{{x, y}, {y, x}} {
		call("save_scope_rules", M{"scope_id": pair[0], "enabled": true, "expected_revision": 1, "categories": []M{{"category_id": child, "coverage": "self"}}, "borrows": []M{{"scope_id": pair[1], "purpose": "特写"}}})
	}
	rules := []M{{"target_kind": "category", "target_id": root, "effect": "general", "purpose": "特写"}}
	save := M{"subject_kind": "asset", "subject_id": b, "expected_revision": 0, "rules": rules}
	call("save_applicability", save)
	for _, op := range []string{"list_scope_rules", "list_categories", "list_applicability"} {
		if len(call(op, M{})["items"].([]any)) == 0 {
			t.Fatal(op)
		}
	}
	q := M{"scope_ids": []any{x}, "purpose": "特写", "limit": 1}
	run("discover_candidates", q, "", "b", "not_found")
	p := call("discover_candidates", q)
	first := p["items"].([]any)[0].(M)
	if first["subject_id"] != a || len(first["reasons"].([]any)) != 2 || p["truncated"] != false {
		t.Fatal(p)
	}
	q["after"] = p["next_after"]
	if page := call("discover_candidates", q); page["items"].([]any)[0].(M)["subject_id"] != b {
		t.Fatal(page)
	}
	save["expected_revision"] = 1
	save["rules"] = append(rules, M{"target_kind": "scope", "target_id": y, "purpose": "特写", "effect": "exclude"})
	call("save_applicability", save)
	run("discover_candidates", q, "", "a", "stale_cursor")
	delete(q, "after")
	if page := call("discover_candidates", q); page["next_after"] != "" {
		t.Fatal(page)
	}
	q["max_nodes"] = 1
	if page := call("discover_candidates", q); page["truncated"] != true {
		t.Fatal(page)
	}
	// Instance-specific rules cannot be widened by other matches.
	delete(q, "max_nodes")
	delete(q, "limit")
	save["expected_revision"] = 2
	save["rules"] = append(rules, M{"target_kind": "asset", "target_id": a, "purpose": "特写", "effect": "exclusive", "within_scope": x})
	call("save_applicability", save)
	if page := call("discover_candidates", q); len(page["items"].([]any)) != 1 {
		t.Fatal(page)
	}
	q["asset_id"] = a
	if page := call("discover_candidates", q); page["items"].([]any)[0].(M)["subject_id"] != b {
		t.Fatal(page)
	}
	q["purpose"] = "人物"
	if page := call("discover_candidates", q); len(page["items"].([]any)) != 1 || len(page["items"].([]any)[0].(M)["reasons"].([]any)) != 1 {
		t.Fatal(page)
	}
	run("save_scope_rules", M{"scope_id": x, "enabled": true, "expected_revision": 1, "categories": []M{}, "borrows": []M{}}, "", "a", "revision_conflict")
	run("save_scope_rules", M{"scope_id": x, "enabled": true, "expected_revision": 2, "categories": []M{}, "borrows": []M{{"scope_id": x, "purpose": "特写"}}}, "", "a", "invalid_input")
	run("save_applicability", save, "", "b", "not_found")
	upload := M{"asset_id": a, "expected_revision": 1, "mime_type": "image/png", "data_base64": "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII="}
	original := run("upload_asset_image", upload, "photo", "a", "")
	replay := run("upload_asset_image", upload, "photo", "a", "")
	if replay["resource_id"] != original["resource_id"] || remote.calls != 3 {
		t.Fatal(replay, remote.calls)
	}
	run("upload_asset_image", upload, "", "b", "not_found")
	generated := call("admit_asset_resource", M{"asset_id": a, "expected_revision": 2, "resource_id": remote.generated})
	if generated["job_id"] != remote.job {
		t.Fatal(generated)
	}
	upload["expected_revision"] = 3
	replaced := call("upload_asset_image", upload)
	if id, err := r.CurrentResource(t.Context(), "a", a.(string), "main", 0); err != nil || id != replaced["resource_id"] {
		t.Fatal(id, err)
	}
	history := call("list_asset_resources", M{"asset_id": a, "history": true})["items"].([]any)
	if len(history) != 3 || history[2].(M)["current"] != false || history[2].(M)["resource_id"] != original["resource_id"] {
		t.Fatal(history)
	}
	run("preview_asset_resource", M{"asset_id": a, "resource_id": original["resource_id"]}, "", "b", "not_found")

	// The upload has completed its remote preflight. A competing edit wins A4.
	upload["expected_revision"] = 4
	raw, _ := json.Marshal(upload)
	op := ops["upload_asset_image"]
	ctx := catalog.WithRequestKey(t.Context(), "race")
	if err := op.Preflight(ctx, "a", raw); err != nil {
		t.Fatal(err)
	}
	call("save_asset", M{"asset_id": a, "name": "新包装", "profile": M{}, "definition_id": remote.definition, "expected_revision": 4})
	if _, err := op.Invoke(ctx, "a", raw); err == nil || err.Error() != "revision_conflict" {
		t.Fatal(err)
	}
	service := svc.ResourceService{Repo: r, Workflow: remote}
	for range 2 {
		if err := service.Reconcile(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if remote.releases != 1 {
		t.Fatalf("released %d references", remote.releases)
	}
	if id, err := r.CurrentResource(t.Context(), "a", a.(string), "main", 0); err != nil || id != replaced["resource_id"] {
		t.Fatal(id, err)
	}
}
