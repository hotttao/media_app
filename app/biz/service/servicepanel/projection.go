package servicepanel

import "encoding/json"

// Keep the product response independent of the catalog transport. In
// particular, even an unexpected content_base64, definition descriptor or
// upstream identity must not be passed on to the browser.
type draftSummary struct {
	WorkflowID string `json:"workflow_id"`
	Name       string `json:"name"`
	Revision   int64  `json:"revision"`
}

type definitionSummary struct {
	DefinitionID string `json:"definition_id"`
	Key          string `json:"key"`
	RootMessage  string `json:"root_message"`
	Digest       string `json:"digest"`
}

type field struct {
	Name     string  `json:"name"`
	Path     []int32 `json:"path"`
	Type     string  `json:"type"`
	Repeated bool    `json:"repeated"`
}

type capability struct {
	InteractiveImage  bool     `json:"interactive_image,omitempty"`
	AutomaticImage    bool     `json:"automatic_image,omitempty"`
	Key               string   `json:"key"`
	Parameter         string   `json:"parameter,omitempty"`
	Binding           string   `json:"binding,omitempty"`
	DefinitionID      string   `json:"definition_id,omitempty"`
	VideoDefinitionID string   `json:"video_definition_id,omitempty"`
	Ports             []string `json:"ports,omitempty"`
	Output            string   `json:"output,omitempty"`
}

type release struct {
	VersionID    string `json:"version_id"`
	WorkflowID   string `json:"workflow_id"`
	DefinitionID string `json:"definition_id"`
	Name         string `json:"name"`
	Revision     int64  `json:"revision"`
	Status       string `json:"status"`
	Digest       string `json:"digest"`
	CreatedAt    string `json:"created_at"`
	RetiredAt    string `json:"retired_at,omitempty"`
}

type step struct {
	NodeKey     string            `json:"node_key"`
	Capability  string            `json:"capability"`
	Binding     string            `json:"binding"`
	OperationID string            `json:"operation_id"`
	Reconcile   bool              `json:"reconcile,omitempty"`
	Status      string            `json:"status"`
	Inputs      map[string]string `json:"inputs"`
	Outputs     map[string]string `json:"outputs"`
}

type job struct {
	JobID      string            `json:"job_id"`
	WorkflowID string            `json:"workflow_id"`
	VersionID  string            `json:"version_id"`
	Name       string            `json:"name"`
	Status     string            `json:"status"`
	Digest     string            `json:"digest"`
	Direct     bool              `json:"direct,omitempty"`
	RetryOf    string            `json:"retry_of,omitempty"`
	CreatedAt  string            `json:"created_at"`
	UpdatedAt  string            `json:"updated_at"`
	Error      string            `json:"error,omitempty"`
	Inputs     map[string]string `json:"inputs"`
	Outputs    map[string]string `json:"outputs"`
	Steps      []step            `json:"steps"`
}

type resource struct {
	EvidenceKind string `json:"evidence_kind,omitempty"`
	ResourceID   string `json:"resource_id"`
	DefinitionID string `json:"definition_id"`
	Name         string `json:"name"`
	MimeType     string `json:"mime_type"`
	Size         int64  `json:"size"`
	Sha256       string `json:"sha256"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	CreatedAt    string `json:"created_at"`
	JobID        string `json:"job_id,omitempty"`
	NodeKey      string `json:"node_key,omitempty"`
	Port         string `json:"port,omitempty"`
}

type edge struct {
	JobID            string `json:"job_id"`
	NodeKey          string `json:"node_key"`
	InputPort        string `json:"input_port"`
	InputResourceID  string `json:"input_resource_id"`
	OutputPort       string `json:"output_port"`
	OutputResourceID string `json:"output_resource_id"`
}

func (d draftSummary) valid() bool {
	return validID(d.WorkflowID) && validText(d.Name, 150) && d.Revision > 0 && d.Revision < 1<<53
}

type page[T any] struct {
	Items []T    `json:"items"`
	Next  string `json:"next_after,omitempty"`
}

func projectPage[T any](data []byte, limit int, check func(T) string) (page[T], bool) {
	var p page[T]
	if json.Unmarshal(data, &p) != nil || p.Items == nil || len(p.Items) > limit {
		return p, false
	}
	var id string
	for _, item := range p.Items {
		id = check(item)
		if !validID(id) {
			return p, false
		}
	}
	return p, p.Next == "" || p.Next == id
}

func (c Command) project(data []byte, actions []string) (any, bool) {
	switch c.Action {
	case "draft.list":
		return projectPage(data, c.Limit, func(d draftSummary) string {
			if !d.valid() {
				return ""
			}
			return d.WorkflowID
		})
	case "draft.get", "draft.save":
		var d struct {
			draftSummary
			Nodes   []Node   `json:"nodes"`
			Actions []string `json:"actions"`
		}
		if json.Unmarshal(data, &d) != nil || !d.valid() || d.WorkflowID != c.ID || !validGraph(d.Name, d.Nodes) {
			return nil, false
		}
		if c.Edit != nil && d.Revision != c.Edit.ExpectedRevision+1 {
			return nil, false
		}
		d.Actions = actions
		return d, true
	case "draft.create":
		var d struct {
			draftSummary
			Ref struct {
				Kind     string `json:"kind"`
				ID       string `json:"id"`
				Revision int64  `json:"revision"`
			} `json:"ref"`
		}
		ok := json.Unmarshal(data, &d) == nil && d.valid() && d.Revision == 1 && d.Ref.Kind == "workflow.draft" && d.Ref.ID == d.WorkflowID && d.Ref.Revision == 1
		return d, ok
	case "definition.list":
		return projectPage(data, c.Limit, func(d definitionSummary) string { return d.DefinitionID })
	case "definition.get":
		var d struct {
			definitionSummary
			Fields    []field `json:"fields"`
			Truncated bool    `json:"truncated"`
		}
		ok := json.Unmarshal(data, &d) == nil && d.DefinitionID == c.ID && d.Fields != nil
		return d, ok
	case "capability.list":
		var d struct {
			page[capability]
			Binding string `json:"binding"`
			Input   string `json:"input"`
			Output  string `json:"output"`
		}
		if json.Unmarshal(data, &d) != nil || d.Items == nil || len(d.Items) > c.Limit {
			return nil, false
		}
		for _, v := range d.Items {
			if !validText(v.Key, 128) {
				return nil, false
			}
		}
		return d, d.Next == "" || len(d.Items) > 0 && d.Items[len(d.Items)-1].Key == d.Next
	case "release.list":
		return projectPage(data, c.Limit, func(r release) string {
			if c.ID != "" && r.WorkflowID != c.ID {
				return ""
			}
			return r.VersionID
		})
	case "release.get":
		var r struct {
			release
			Plan struct {
				Compiler string `json:"compiler"`
				Nodes    []Node `json:"nodes"`
			} `json:"plan"`
		}
		ok := json.Unmarshal(data, &r) == nil && r.VersionID == c.ID && r.Plan.Nodes != nil
		return r, ok
	case "job.list":
		return projectPage(data, c.Limit, func(j job) string { return j.JobID })
	case "job.get":
		var j job
		ok := json.Unmarshal(data, &j) == nil && j.JobID == c.ID
		return j, ok
	case "resource.list":
		return projectPage(data, c.Limit, func(r resource) string { return r.ResourceID })
	case "resource.get":
		var r resource
		ok := json.Unmarshal(data, &r) == nil && r.ResourceID == c.ID
		return r, ok
	case "resource.trace":
		var trace struct {
			Resources []resource `json:"resources"`
			Edges     []edge     `json:"edges"`
			Truncated bool       `json:"truncated"`
		}
		ok := json.Unmarshal(data, &trace) == nil && len(trace.Resources) > 0 && trace.Resources[0].ResourceID == c.ID && trace.Edges != nil
		return trace, ok
	}
	return nil, false
}
