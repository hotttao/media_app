package definitions

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"media_app/app/biz/shared/catalog"
	"media_app/internal/mcpprotocol"
)

const (
	definitionID = "0e25f122-f812-48e3-9e51-ceb1d0844cb7"
	tokenA       = "11111111111111111111111111111111"
	tokenB       = "22222222222222222222222222222222"
)

func checkCode(t *testing.T, err error, want string) {
	t.Helper()
	var failure *catalog.Failure
	if !errors.As(err, &failure) || failure.Code != want || failure.Details != nil {
		t.Fatalf("want %q, got %#v", want, err)
	}
}

func TestConfig(t *testing.T) {
	if c, err := Load(""); err != nil || c != nil {
		t.Fatal("standalone deployment should not require workflow configuration")
	}
	for _, raw := range []string{"https://example.org/mcp", "http://[::1]:18093/mcp", "http://localhost:18093/mcp"} {
		if !validEndpoint(raw) {
			t.Errorf("rejected %q", raw)
		}
	}
	for _, raw := range []string{"http://example.org", "http://localhost.example.org", "https://x:y@example.org", "https://example.org/mcp?token=x", "file:///mcp", "/mcp"} {
		if validEndpoint(raw) {
			t.Errorf("accepted %q", raw)
		}
	}
	path := filepath.Join(t.TempDir(), "workflow.json")
	for _, raw := range []string{
		`{"url":"http://127.0.0.1","tokens":{}}`,
		`{"url":"http://127.0.0.1","tokens":{"a":"short"}}`,
		`{"url":"http://127.0.0.1","tokens":{"a":"` + tokenA + `","b":"` + tokenA + `"}}`,
		`{"url":"http://127.0.0.1","tokens":{"a":"` + tokenA + `"},"unexpected":true}`,
	} {
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err == nil {
			t.Error("accepted invalid file")
		}
	}
	valid := `{"url":"http://127.0.0.1/mcp","tokens":{"a":"` + tokenA + `","b":"` + tokenB + `"}}`
	if err := os.WriteFile(path, []byte(valid), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("accepted public config")
	}
}

type upstream struct {
	t     *testing.T
	owner string
}

func (u upstream) Call(_ context.Context, method string, raw []byte) ([]byte, bool, error) {
	if method != "tools/call" {
		return nil, false, nil
	}
	var req struct {
		Name      string `json:"name"`
		Arguments struct {
			Items []struct {
				Input map[string]any `json:"input"`
			} `json:"items"`
		} `json:"arguments"`
	}
	if json.Unmarshal(raw, &req) != nil || len(req.Arguments.Items) != 1 {
		u.t.Error("expected a single catalog tool input")
		return nil, true, errors.New("bad request")
	}
	args := req.Arguments.Items[0].Input
	var data any
	switch req.Name {
	case "list_definitions":
		if len(args) != 1 || args["limit"] != float64(1) {
			u.t.Errorf("bad list input: %+v", args)
		}
		data = map[string]any{"items": []any{map[string]any{"key": u.owner, "definition_id": definitionID, "root_message": "media.Product", "digest": "abc", "descriptor_set": "private"}}, "next_after": definitionID}
	case "describe_definition":
		if len(args) != 1 || args["definition_id"] != definitionID {
			u.t.Errorf("bad describe input: %+v", args)
		}
		if u.owner == "b" {
			return []byte(`{"content":[],"isError":true,"structuredContent":{"results":[{"code":"not_found","details":"sensitive"}]}}`), true, nil
		}
		data = map[string]any{
			"definition_id": definitionID, "key": u.owner, "root_message": "media.Product", "digest": strings.Repeat("a", 64),
			"descriptor_set": "private", "truncated": true,
			"fields": []any{
				map[string]any{"name": "info", "type": "media.Info", "path": []int{1}, "repeated": false},
				map[string]any{"name": "info.tags", "type": "string", "path": []int{1, 3}, "repeated": true, "secret": "private"},
			},
		}
	case "get_definition":
		if len(args) != 1 || args["definition_id"] != definitionID {
			u.t.Errorf("bad get input: %+v", args)
		}
		if u.owner == "b" {
			return []byte(`{"content":[],"isError":true,"structuredContent":{"results":[{"code":"not_found","details":"sensitive"}]}}`), true, nil
		}
		data = map[string]any{"definition_id": definitionID, "descriptor_set": "private"}
	default:
		u.t.Errorf("unexpected tool %q", req.Name)
		return nil, true, errors.New("unexpected tool")
	}
	out, err := json.Marshal(map[string]any{"content": []any{}, "structuredContent": map[string]any{"results": []any{map[string]any{"data": data}}}})
	return out, true, err
}

func TestMCPPerOwner(t *testing.T) {
	server := httptest.NewServer(mcpprotocol.NewNamedHandler("workflow", true, func(_ context.Context, headers http.Header) (mcpprotocol.Caller, int, error) {
		switch headers.Get("Authorization") {
		case "Bearer " + tokenA:
			return upstream{t, "a"}, 200, nil
		case "Bearer " + tokenB:
			return upstream{t, "b"}, 200, nil
		default:
			return nil, 401, errors.New("secret")
		}
	}))
	defer server.Close()
	c := &Client{endpoint: server.URL, tokens: map[string]string{"a": tokenA, "b": tokenB, "wrong": "rejected"}}
	for _, owner := range []string{"a", "b"} {
		page, err := c.List(t.Context(), owner, "", 1)
		if err != nil || len(page.Items) != 1 || page.Items[0].Key != owner || page.NextAfter != definitionID {
			t.Fatalf("owner %s: %+v %v", owner, page, err)
		}
		raw, _ := json.Marshal(page)
		if strings.Contains(string(raw), "private") {
			t.Error("descriptor leaked")
		}
	}
	if err := c.Verify(t.Context(), "a", definitionID); err != nil {
		t.Fatal(err)
	}
	checkCode(t, c.Verify(t.Context(), "b", definitionID), "not_found")
	checkCode(t, c.Verify(t.Context(), "wrong", definitionID), "workflow_unauthorized")
	checkCode(t, c.Verify(t.Context(), "missing", definitionID), "workflow_unauthorized")

	desc, err := c.Describe(t.Context(), "a", definitionID)
	if err != nil || desc.DefinitionID != definitionID || desc.Key != "a" || !desc.Truncated || len(desc.Fields) != 2 {
		t.Fatalf("unexpected description: %+v %v", desc, err)
	}
	raw, err := json.Marshal(desc)
	if err != nil || strings.Contains(string(raw), "private") ||
		!strings.Contains(string(raw), `"fields":[{"name":"info","type":"media.Info","path":[1],"repeated":false},{"name":"info.tags","type":"string","path":[1,3],"repeated":true}]`) {
		t.Fatalf("unexpected field projection: %s %v", raw, err)
	}
	_, err = c.Describe(t.Context(), "b", definitionID)
	checkCode(t, err, "not_found")
	_, err = c.Describe(t.Context(), "wrong", definitionID)
	checkCode(t, err, "workflow_unauthorized")
}

func TestMCPRejectsRedirect(t *testing.T) {
	var redirected atomic.Bool
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/unexpected" {
			redirected.Store(true)
			w.WriteHeader(401)
			return
		}
		http.Redirect(w, r, "/unexpected", http.StatusTemporaryRedirect)
	}))
	defer s.Close()
	c := &Client{endpoint: s.URL, tokens: map[string]string{"a": tokenA}}
	checkCode(t, c.Verify(t.Context(), "a", definitionID), "workflow_unavailable")
	if redirected.Load() {
		t.Fatal("MCP request followed redirect")
	}
}
