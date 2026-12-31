package catalogmcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"

	"media_app/app/biz/service/servicepanel"
)

func (a *webAPI) registerWorkflow(h *server.Hertz) {
	const base = "/api/app/"
	for _, r := range []struct{ method, path, action string }{
		{"GET", "workflows", "draft.list"},
		{"POST", "workflows", "draft.create"},
		{"GET", "workflows/:id", "draft.get"},
		{"PUT", "workflows/:id", "draft.save"},
		{"GET", "workflow-definitions", "definition.list"},
		{"GET", "workflow-definitions/:id", "definition.get"},
		{"GET", "workflow-capabilities", "capability.list"},
		{"GET", "workflows/:id/releases", "release.list"},
		{"GET", "workflow-releases", "release.list"},
		{"GET", "workflow-releases/:id", "release.get"},
		{"GET", "workflow-jobs", "job.list"},
		{"GET", "workflow-jobs/:id", "job.get"},
		{"GET", "workflow-resources", "resource.list"},
		{"GET", "workflow-resources/:id", "resource.get"},
		{"GET", "workflow-resources/:id/trace", "resource.trace"},
	} {
		path := base + r.path
		h.Handle(r.method, path, func(ctx context.Context, c *app.RequestContext) {
			p, policy, ok := a.panelPolicy(c, servicepanel.WorkflowService)
			if !ok {
				return
			}
			if !c.IsGet() && !webJSON(c, 2<<20) {
				return
			}
			cmd := servicepanel.Command{Action: r.action, ID: strings.ToLower(c.Param("id"))}
			if !workflowArgs(c, path, &cmd) {
				webError(c, 400, "invalid_request")
				return
			}
			out, problem := servicepanel.Workflow(ctx, a.platform, p.owner, policy, cmd)
			if problem != nil {
				c.JSON(problem.Status, problem)
				return
			}
			c.JSON(200, out)
		})
	}
}

func workflowArgs(c *app.RequestContext, path string, cmd *servicepanel.Command) bool {
	raw, query, hasQuery := strings.Cut(string(c.Request.Header.RequestURI()), "?")
	if raw != strings.Replace(path, ":id", c.Param("id"), 1) || len(query) > 2048 || strings.ContainsAny(raw, "%\\") {
		return false
	}
	if !c.IsGet() {
		if hasQuery {
			return false
		}
		cmd.Edit = new(servicepanel.DraftEdit)
		return decodeEdit(c.Request.Body(), cmd.Action == "draft.save", cmd.Edit)
	}
	if len(c.Request.Body()) != 0 {
		return false
	}
	if !strings.HasSuffix(cmd.Action, ".list") {
		return !hasQuery
	}
	args, err := url.ParseQuery(query)
	if err != nil {
		return false
	}
	cmd.Limit = 20
	for k, vs := range args {
		if len(vs) != 1 || vs[0] == "" {
			return false
		}
		switch k {
		case "after":
			cmd.After = vs[0]
		case "limit":
			cmd.Limit, err = strconv.Atoi(vs[0])
			if err != nil || strconv.Itoa(cmd.Limit) != vs[0] {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// Reject duplicate fields and unexpected keys even if their value is null.
// In particular, creation and replacement cannot be selected by the JSON body.
func decodeEdit(body []byte, update bool, dst *servicepanel.DraftEdit) bool {
	fields := map[string]any{"name": &dst.Name, "nodes": &dst.Nodes, "request_key": &dst.RequestKey}
	if update {
		fields["expected_revision"] = &dst.ExpectedRevision
	}
	return decodeFields(body, fields)
}

func decodeFields(body []byte, fields map[string]any, optional ...string) bool {
	if !json.Valid(body) || !utf8.Valid(body) {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	first, err := dec.Token()
	if err != nil || first != json.Delim('{') {
		return false
	}
	for dec.More() {
		t, err := dec.Token()
		key, ok := t.(string)
		if err != nil || !ok || fields[key] == nil || dec.Decode(fields[key]) != nil {
			return false
		}
		delete(fields, key)
	}
	for _, key := range optional {
		delete(fields, key)
	}
	return len(fields) == 0
}
