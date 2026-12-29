package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"media_app/app/biz/shared/catalog"
	"media_app/app/biz/shared/client/platform"
)

func TestPlatformWorkflowIsBoundToManagedUser(t *testing.T) {
	const def = "2c139699-1cbd-403f-bad7-116288f95304"
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if path, ok := strings.CutPrefix(r.URL.Path, "/apps/v1/users/"); ok {
			id, key, ok := r.BasicAuth()
			if !ok || id != "app-id" || key != "test-secret" {
				t.Error("missing client credentials")
			}
			user, action, _ := strings.Cut(path, "/")
			if user != "customer-a" && user != "customer-b" {
				t.Error("wrong external ID")
			}
			switch r.Method + " " + action {
			case "PUT ":
				fmt.Fprintf(w, `{"external_id":%q}`, user)
			case "POST token":
				fmt.Fprintf(w, `{"access_token":"platform-%s","expires_in":600}`, user)
			default:
				t.Error("unexpected workspace provisioning")
			}
			return
		}
		if r.Method != "POST" || r.URL.RequestURI() != "/_saas/media-workflow/catalog" ||
			r.Header.Get("Content-Type") != "application/json" || r.Header.Get("X-Workspace-ID") != "" ||
			r.Header.Get("X-Platform-Caller") != "" || r.Header.Get("Cookie") != "" {
			t.Error("unexpected request to platform")
			w.WriteHeader(500)
			return
		}
		var request struct {
			Name  string         `json:"name"`
			Input map[string]any `json:"input"`
			Key   string         `json:"request_key"`
		}
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if dec.Decode(&request) != nil || request.Input == nil {
			t.Error("expected one catalog operation")
		}
		calls.Add(1)
		subject := "customer-a"
		if request.Name == "get_resource" {
			subject = "customer-b"
		}
		if r.Header.Get("Authorization") != "Bearer platform-"+subject {
			t.Error("credential crossed owner boundary")
		}
		switch request.Name {
		case "list_definitions":
			if request.Input["limit"] != float64(8) || request.Key != "" {
				t.Error("wrong pagination")
			}
			fmt.Fprintf(w, `{"data":{"items":[{"definition_id":%q,"key":"demo","root_message":"demo.Image","digest":"digest"}]}}`, def)
		case "get_definition":
			if request.Input["definition_id"] != def {
				t.Error("wrong definition")
			}
			fmt.Fprintf(w, `{"data":{"definition_id":%q}}`, def)
		case "import_resource", "retain_resource":
			if request.Key != "request:"+request.Name {
				t.Error("lost idempotency key")
			}
			io.WriteString(w, `{"data":{"resource_id":"one"}}`)
		case "get_resource":
			io.WriteString(w, `{"code":"not_found","details":"private data"}`)
		case "release_resource":
			io.WriteString(w, `{"code":"request_conflict"}`)
		case "submit_job":
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, `{"error":"internal error"}`)
		case "trace_resource":
			w.WriteHeader(http.StatusServiceUnavailable)
		case "get_job":
			io.WriteString(w, `{"results":[{"data":{}}]}`)
		default:
			t.Error("unexpected operation")
		}
	}))
	defer s.Close()
	dir := t.TempDir()
	cfg := filepath.Join(dir, "platform.json")
	data := fmt.Sprintf(`{"platform_url":%q,"client_id":"app-id","client_secret":"test-secret","users":[
	{"owner":"writer","external_id":"customer-a","display_name":"Writer","read_only":false},
	{"owner":"reader","external_id":"customer-b","display_name":"Reader","read_only":true}]}`, s.URL)
	if err := os.WriteFile(cfg, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	agents, err := platform.Load(cfg)
	if err != nil {
		t.Fatal(err)
	}
	standalone := filepath.Join(dir, "standalone.json")
	remote, err := workflowClient(agents, standalone)
	if err != nil || remote == nil {
		t.Fatalf("platform attempted to load absent standalone file: %v", err)
	}
	if _, err := workflowClient(nil, standalone); err == nil {
		t.Fatal("standalone configuration silently ignored")
	}
	if err := os.WriteFile(standalone, []byte(fmt.Sprintf(`{"url":"%s/mcp","tokens":{"writer":"static-credential-never-forwarded-to-platform"}}`, s.URL)), 0600); err != nil {
		t.Fatal(err)
	}
	if client, err := workflowClient(nil, standalone); err != nil || client == nil {
		t.Fatal("standalone mode unavailable")
	}
	remote, err = workflowClient(agents, standalone)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	page, err := remote.List(ctx, "writer", "", 8)
	if err != nil || len(page.Items) != 1 || page.Items[0].DefinitionID != def {
		t.Fatalf("list: %v", err)
	}
	if err := remote.Verify(ctx, "writer", def); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"import_resource", "retain_resource"} {
		var result map[string]string
		if err := remote.Call(ctx, "writer", tool, map[string]string{"definition_id": def}, "request:"+tool, &result); err != nil || result["resource_id"] != "one" {
			t.Errorf("failed %s: %v", tool, err)
		}
	}
	for _, tc := range []struct{ owner, tool, want string }{
		{"reader", "get_resource", "not_found"},
		{"reader", "import_resource", "workflow_unauthorized"},
		{"reader", "new_action", "workflow_unauthorized"},
		{"customer-a", "list_definitions", "workflow_unauthorized"},
		{"missing", "list_definitions", "workflow_unauthorized"},
		{"writer", "release_resource", "request_conflict"},
		{"writer", "submit_job", "workflow_unauthorized"},
		{"writer", "trace_resource", "workflow_unavailable"},
		{"writer", "get_job", "workflow_unavailable"},
	} {
		var f *catalog.Failure
		err := remote.Call(ctx, tc.owner, tc.tool, map[string]string{}, "", &struct{}{})
		if !errors.As(err, &f) || f.Code != tc.want || f.Details != nil {
			t.Errorf("%s expected %s, got %v", tc.tool, tc.want, err)
		}
	}
	if calls.Load() != 9 {
		t.Fatalf("unexpected request count %d", calls.Load())
	}
}
