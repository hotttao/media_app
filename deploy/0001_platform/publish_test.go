//go:build ignore

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"media_infra/control_plane/biz/domain/application"
)

func TestPublish(t *testing.T) {
	dir := os.Getenv("SAMPLE_DIR")
	t.Setenv("MCP_PROXY_PRIVATE_ORIGINS", "http://media-app:18094,http://other:8100")
	if !origin("http://127.0.0.1:18000") || origin("http://media-app:18094") || !mcpOrigin("http://media-app:18094") || mcpOrigin("http://media-app:1809") || mcpOrigin("http://other:8100/mcp") {
		t.Fatal("platform and gateway origins must use separate policies")
	}
	t.Setenv("MEDIA_APP_ORIGIN", "https://media.example.org")
	t.Setenv("MEDIA_WORKFLOW_ORIGIN", "https://workflow.example.org")
	t.Setenv("MEDIA_PROVIDER", "test-provider")
	t.Setenv("MEDIA_MODEL", "test/model:1")
	remote, err := render(dir, true, false)
	if err != nil {
		t.Fatal(err)
	}
	in, err := application.Parse(remote.spec, false)
	if err != nil || in.Spec.Servers["media-workflow"].Identify || in.Spec.Servers["media-workflow"].URL != "https://workflow.example.org/mcp" {
		t.Fatal("invalid Workflow binding")
	}
	for _, readers := range []bool{false, true} {
		for _, producer := range []bool{false, true} {
			release, err := render(dir, readers, producer)
			if err != nil {
				t.Fatal(err)
			}
			spec, err := application.Parse(release.spec, false)
			if err != nil {
				t.Fatal(err)
			}
			for id, a := range spec.Spec.Agents {
				_, bound := a.MCP["media-workflow"]
				want := id == "producer" && producer || readers && slices.Contains([]string{"visual", "editor", "closeup"}, id)
				if bound != want {
					t.Fatalf("unexpected role %s (readers=%v producer=%v)", id, readers, producer)
				}
			}
		}
	}
	t.Setenv("MEDIA_WORKFLOW_ORIGIN", "https://media.example.org:443")
	if _, err := render(dir, true, false); err == nil {
		t.Fatal("accepted same origin")
	}
	r, err := render(dir, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(r.spec), "media-workflow") || len(r.prompts) != 8 {
		t.Fatal("unsafe default bindings")
	}
	var calls []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, secret, ok := r.BasicAuth()
		if !ok || user != "media" || secret != "test-secret" {
			t.Error("missing Basic")
		}
		calls = append(calls, r.Method+" "+r.URL.RequestURI())
		b, _ := io.ReadAll(r.Body)
		switch {
		case r.URL.Path == "/apps/v1/spec":
			in, err := application.Parse(b, false)
			if err != nil || len(in.Spec.Agents) != 8 || !in.Spec.Servers["media-app"].Identify || in.Spec.Agents["producer"].Model.Name != "test/model:1" {
				t.Errorf("bad rendered request: %v", err)
			}
			io.WriteString(w, `{"version":1,"changed":true,"plan":[]}`)
		case strings.HasPrefix(r.URL.Path, "/apps/v1/prompts/"):
			var payload struct{ Content string }
			if r.Method != "PUT" || json.Unmarshal(b, &payload) != nil || payload.Content == "" {
				t.Error("empty prompt")
			}
			w.WriteHeader(http.StatusCreated)
			io.WriteString(w, `{"version":1}`)
		case r.URL.Path == "/apps/v1/spec/status":
			io.WriteString(w, `{"version":1,"agents":[]}`)
		default:
			t.Error("unexpected path")
		}
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "platform.json")
	if err := os.WriteFile(path, []byte(`{"platform_url":"`+server.URL+`","client_id":"media","client_secret":"test-secret","users":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := config(path)
	if err != nil {
		t.Fatal(err)
	}
	preview := "PUT /apps/v1/spec?dry_run=true"
	if err := d.publish(r, false); err != nil || !slices.Equal(calls, []string{preview}) {
		t.Fatalf("unexpected preview %v %v", calls, err)
	}
	calls = nil
	if err := d.publish(r, true); err != nil || len(calls) != 11 || !slices.Equal(calls[8:], []string{preview, "PUT /apps/v1/spec", "GET /apps/v1/spec/status"}) {
		t.Fatalf("unexpected apply %v %v", calls, err)
	}
}
