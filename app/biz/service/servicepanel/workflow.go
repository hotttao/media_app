package servicepanel

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	nap "media_infra/pkg/server-sdk"
)

type operation struct {
	tool        string
	target      string
	list, write bool
}

// This is the complete product API. A platform or plugin permission to run
// additional tools is never sufficient to make those tools reachable here.
var operations = map[string]operation{
	"draft.list":      {"list_workflow_drafts", "", true, false},
	"draft.get":       {"get_workflow_draft", "workflow_id", false, false},
	"draft.create":    {"create_workflow_draft", "", false, true},
	"draft.save":      {"save_workflow_draft", "workflow_id", false, true},
	"definition.list": {"list_definitions", "", true, false},
	"definition.get":  {"describe_definition", "definition_id", false, false},
	"capability.list": {"list_workflow_capabilities", "", true, false},
	"release.list":    {"list_workflow_releases", "workflow_id", true, false},
	"release.get":     {"get_workflow_release", "version_id", false, false},
	"job.list":        {"list_jobs", "", true, false},
	"job.get":         {"get_job", "job_id", false, false},
	"resource.list":   {"list_resources", "", true, false},
	"resource.get":    {"get_resource", "resource_id", false, false},
	"resource.trace":  {"trace_resource", "resource_id", false, false},
}

type Command struct {
	Action string
	ID     string
	Limit  int
	After  string
	Edit   *DraftEdit
}

type DraftEdit struct {
	Name             string `json:"name"`
	Nodes            []Node `json:"nodes"`
	RequestKey       string `json:"request_key"`
	ExpectedRevision int64  `json:"expected_revision"`
}

type Node struct {
	Key    string `json:"key"`
	Inputs []struct {
		Port         string  `json:"port"`
		DefinitionID string  `json:"definition_id"`
		Path         []int32 `json:"path"`
		Usage        string  `json:"usage,omitempty"`
	} `json:"inputs"`
	Links []struct {
		Port   string `json:"port"`
		Source string `json:"source"`
		Output string `json:"output"`
	} `json:"links,omitempty"`
	DefinitionID string `json:"definition_id,omitempty"`
	Capability   string `json:"capability,omitempty"`
	Binding      string `json:"binding,omitempty"`
	Params       *struct {
		Size  *int `json:"size,omitempty"`
		Angle *int `json:"angle,omitempty"`
	} `json:"params,omitempty"`
}

func validID(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id != uuid.Nil && id.String() == value
}
func validText(value string, max int) bool {
	return value != "" && strings.TrimSpace(value) == value && utf8.RuneCountInString(value) <= max && !strings.ContainsAny(value, "\x00\r\n")
}

func validGraph(name string, nodes []Node) bool {
	if !validText(name, 150) || nodes == nil || len(nodes) > 256 {
		return false
	}
	for _, node := range nodes {
		if node.Key == "" || node.Inputs == nil {
			return false
		}
		for _, input := range node.Inputs {
			if input.Port == "" || !validID(input.DefinitionID) || input.Path == nil {
				return false
			}
		}
	}
	return true
}

func (cmd Command) request(op operation) ([]byte, bool) {
	input := map[string]any{}
	if cmd.ID != "" {
		if op.target == "" || !validID(cmd.ID) {
			return nil, false
		}
		input[op.target] = cmd.ID
	} else if op.target != "" && !op.list {
		return nil, false
	}
	if op.list {
		if cmd.Limit < 1 || cmd.Limit > 100 {
			return nil, false
		}
		input["limit"] = cmd.Limit
		if cmd.After != "" {
			if cmd.Action == "capability.list" && !validText(cmd.After, 128) || cmd.Action != "capability.list" && !validID(cmd.After) {
				return nil, false
			}
			input["after"] = cmd.After
		}
	} else if cmd.After != "" || cmd.Limit != 0 {
		return nil, false
	}
	row := map[string]any{"name": op.tool, "input": input}
	if op.write != (cmd.Edit != nil) {
		return nil, false
	}
	if edit := cmd.Edit; edit != nil {
		if !validText(edit.RequestKey, 128) || !validGraph(edit.Name, edit.Nodes) {
			return nil, false
		}
		if cmd.Action == "draft.save" {
			if edit.ExpectedRevision < 1 || edit.ExpectedRevision >= 1<<53-1 {
				return nil, false
			}
			input["expected_revision"] = edit.ExpectedRevision
		} else if edit.ExpectedRevision != 0 {
			return nil, false
		}
		input["name"], input["nodes"] = edit.Name, edit.Nodes
		row["request_key"] = edit.RequestKey
	}
	body, err := json.Marshal(row)
	return body, err == nil && len(body) <= 2<<20
}

type Gateway interface {
	WorkflowRequest(context.Context, string, bool, []byte, int64) ([]byte, error)
}

func Workflow(ctx context.Context, gateway Gateway, owner string, policy nap.PanelTrust, cmd Command) (any, *Failure) {
	op, known := operations[cmd.Action]
	if !known || policy.Service != WorkflowService || !slices.Contains(policy.Actions, cmd.Action) {
		return nil, fail(403, "forbidden")
	}
	body, ok := cmd.request(op)
	if !ok {
		return nil, fail(400, "invalid_request")
	}
	data, err := gateway.WorkflowRequest(ctx, owner, op.write, body, 8<<20)
	if err != nil {
		return nil, UpstreamFailure(err, false)
	}
	var result struct {
		Code string          `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(data, &result) != nil {
		return nil, fail(502, "upstream_invalid")
	}
	if result.Code != "" {
		switch result.Code {
		case "not_found", "unavailable":
			return nil, fail(404, "unavailable")
		case "forbidden", "read_only":
			return nil, fail(403, "forbidden")
		case "request_conflict", "revision_conflict":
			return nil, fail(409, result.Code)
		case "invalid_request", "invalid_input", "invalid_request_key", "unbound_node", "capability_unavailable", "definition_mismatch":
			return nil, fail(400, result.Code)
		case "workflow_unavailable", "temporarily_unavailable":
			return nil, fail(503, "workflow_unavailable")
		default:
			return nil, fail(502, "upstream_invalid")
		}
	}
	out, ok := cmd.project(result.Data, policy.Actions)
	if !ok {
		return nil, fail(502, "upstream_invalid")
	}
	return out, nil
}
