package servicepanel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	nap "media_infra/pkg/server-sdk"
)

const exampleID = "11e71aa5-725e-4553-8d02-d76533f03326"
const anotherID = "53d9708e-eb12-4916-94ef-b6d472b3156e"

type catalogFunc func([]byte) ([]byte, error)

func (f catalogFunc) WorkflowRequest(_ context.Context, owner string, write bool, b []byte, max int64) ([]byte, error) {
	if owner != "test" || write || max <= 0 || max > 8<<20 {
		return nil, errors.New("unexpected identity, access or size")
	}
	return f(b)
}

func TestCatalogReadProjection(t *testing.T) {
	const draft = `{"workflow_id":"` + exampleID + `","name":"example","revision":2,"nodes":[]}`
	const release = `{"version_id":"` + exampleID + `","workflow_id":"` + exampleID + `","status":"retired","plan":{"nodes":[],"definitions":{"metadata":"secret"}}}`
	const resource = `{"resource_id":"` + exampleID + `","name":"result","content_base64":"secret"}`
	const job = `{"job_id":"` + exampleID + `","status":"succeeded","outputs":{"image":"` + exampleID + `"},"lease":"secret"}`
	const definition = `{"definition_id":"` + exampleID + `","fields":[],"descriptor_set":"secret"}`
	for _, tc := range []struct{ action, tool, target, dto string }{
		{"draft.get", "get_workflow_draft", "workflow_id", draft},
		{"draft.list", "list_workflow_drafts", "", draft},
		{"definition.get", "describe_definition", "definition_id", definition},
		{"definition.list", "list_definitions", "", definition},
		{"capability.list", "list_workflow_capabilities", "", `{"key":"builtin.copy","owner":"secret"}`},
		{"release.list", "list_workflow_releases", "workflow_id", release},
		{"release.list", "list_workflow_releases", "", release},
		{"release.get", "get_workflow_release", "version_id", release},
		{"job.get", "get_job", "job_id", job},
		{"job.list", "list_jobs", "", job},
		{"resource.get", "get_resource", "resource_id", resource},
		{"resource.list", "list_resources", "", resource},
		{"resource.trace", "trace_resource", "resource_id", `{"resources":[` + resource + `],"edges":[]}`},
	} {
		t.Run(tc.action, func(t *testing.T) {
			policy := nap.PanelTrust{Service: WorkflowService, Actions: []string{tc.action}}
			cmd := Command{Action: tc.action}
			if tc.target != "" {
				cmd.ID = exampleID
			}
			data := tc.dto
			if strings.HasSuffix(tc.action, ".list") {
				cmd.Limit, cmd.After = 5, anotherID
				if tc.action == "capability.list" {
					cmd.After = "builtin.crop"
				}
				data = `{"items":[` + data + `]}`
			}
			result, problem := Workflow(t.Context(), catalogFunc(func(body []byte) ([]byte, error) {
				var row struct {
					Name  string         `json:"name"`
					Input map[string]any `json:"input"`
				}
				if json.Unmarshal(body, &row) != nil || row.Name != tc.tool {
					t.Errorf("unexpected tool %s", body)
				}
				if tc.target != "" && row.Input[tc.target] != exampleID {
					t.Error("id mismatch")
				}
				if cmd.Limit != 0 && (row.Input["limit"] != float64(cmd.Limit) || row.Input["after"] != cmd.After) {
					t.Error("invalid cursor")
				}
				if _, exists := row.Input["include_content"]; exists {
					t.Error("requested resource bytes")
				}
				return []byte(`{"data":` + data + `}`), nil
			}), "test", policy, cmd)
			if problem != nil {
				t.Fatal(problem)
			}
			raw, err := json.Marshal(result)
			if err != nil || strings.Contains(string(raw), "secret") {
				t.Fatal("unsafe projection", string(raw))
			}
			if tc.action == "release.get" && !strings.Contains(string(raw), "retired") {
				t.Fatal("lost release state")
			}
		})
	}
}

func TestCatalogFailuresAreSafe(t *testing.T) {
	cmd := Command{Action: "draft.get", ID: exampleID}
	policy := nap.PanelTrust{Service: WorkflowService, Actions: []string{cmd.Action}}
	for _, tc := range []struct {
		response string
		err      error
		status   int
	}{
		{`{"data":{"workflow_id":"` + anotherID + `","name":"foreign","revision":1,"nodes":[]}}`, nil, 502},
		{`{"results":[{"data":{}}]}`, nil, 502},
		{`{"data":null}`, nil, 502},
		{`{"code":"unexpected_secret"}`, nil, 502},
		{`{"code":"request_conflict"}`, nil, 409},
		{`{"code":"not_found","details":{"secret":"value"}}`, nil, 404},
		{`{"code":"forbidden"}`, nil, 403},
		{"", context.DeadlineExceeded, 503},
		{"", errors.New("internal secret"), 502},
	} {
		out, err := Workflow(t.Context(), catalogFunc(func(body []byte) ([]byte, error) { return []byte(tc.response), tc.err }), "test", policy, cmd)
		if out != nil || err == nil || err.Status != tc.status || strings.Contains(fmt.Sprint(err), "secret") {
			t.Errorf("case %q: %v %v", tc.response, out, err)
		}
	}
}

func TestValidatedPolicies(t *testing.T) {
	p := nap.PanelTrust{Service: "report", Panel: "viewer", Plugin: "chart", HostAPI: "nap.panel/v1", Actions: []string{"report.get"}, Artifacts: []nap.PanelArtifact{{Version: "v1", SHA256: strings.Repeat("1", 64)}}}
	raw, _ := json.Marshal(p)
	path := filepath.Join(t.TempDir(), "policy.json")
	write := func(value string) {
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	approved := "[" + string(raw) + "]"
	write(approved)
	if v, e := Policy(path, "report", false); e != nil || len(v.Actions) != 1 {
		t.Fatal("unexpected denial")
	}
	if _, e := Policy(path, "media-workflow", false); e == nil || e.Status != 404 {
		t.Fatal("unapproved service")
	}
	for _, invalid := range []string{"null", approved + "[]", strings.Replace(approved, "nap.panel/v1", "other", 1), "[" + string(raw) + "," + string(raw) + "]", strings.Replace(approved, "{", `{"foreign":true,`, 1)} {
		write(invalid)
		if _, e := Policy(path, "report", false); e == nil || e.Status != 503 {
			t.Fatal("accepted invalid policy")
		}
	}
}
