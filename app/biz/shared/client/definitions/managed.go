package definitions

import (
	"context"
	"encoding/json"

	"media_app/app/biz/shared/catalog"
)

// CatalogPost resolves the authenticated local owner to a managed user. The
// caller cannot supply a destination, external ID or platform credential.
type CatalogPost func(ctx context.Context, owner string, write bool, body []byte, maxResponse int64) ([]byte, error)

func Managed(post CatalogPost) *Client {
	return &Client{managed: post}
}

func (c *Client) callManaged(ctx context.Context, owner, tool string, input any, requestKey string, limit int64, out any) error {
	// The management API accepts one catalog item, not an MCP batch.
	body, err := json.Marshal(struct {
		Name       string `json:"name"`
		Input      any    `json:"input"`
		RequestKey string `json:"request_key,omitempty"`
	}{tool, input, requestKey})
	if err != nil || len(body) > 2<<20 {
		return catalog.Fail("invalid_input", nil)
	}
	// New operations are restricted until explicitly reviewed for read access.
	write := true
	switch tool {
	case "list_definitions", "get_definition", "describe_definition", "get_resource", "trace_resource", "list_resources",
		"list_workflow_releases", "get_workflow_release", "list_jobs", "get_job",
		"list_workflow_capabilities", "list_workflow_drafts", "get_workflow_draft":
		write = false
	}
	raw, err := c.managed(ctx, owner, write, body, limit)
	if err != nil {
		return err
	}
	var row workflowResult
	if json.Unmarshal(raw, &row) != nil {
		return catalog.Fail("workflow_unavailable", nil)
	}
	return row.decode(out, false)
}
