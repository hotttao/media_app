package definitions

import (
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"media_app/app/biz/shared/catalog"
)

type Summary struct {
	DefinitionID string `json:"definition_id"`
	Key          string `json:"key"`
	RootMessage  string `json:"root_message"`
	Digest       string `json:"digest"`
}

type Page struct {
	Items     []Summary `json:"items"`
	NextAfter string    `json:"next_after,omitempty"`
}

func (c *Client) List(ctx context.Context, owner, after string, limit int) (Page, error) {
	input := map[string]any{"limit": limit}
	if after != "" {
		input["after"] = after
	}
	var page Page
	if err := c.call(ctx, owner, "list_definitions", input, &page); err != nil {
		return Page{}, err
	}
	if page.Items == nil || len(page.Items) > limit {
		return Page{}, catalog.Fail("workflow_unavailable", nil)
	}
	for _, item := range page.Items {
		if len(item.DefinitionID) != 36 || uuid.Validate(item.DefinitionID) != nil || item.Key == "" || item.RootMessage == "" || item.Digest == "" {
			return Page{}, catalog.Fail("workflow_unavailable", nil)
		}
	}
	if page.NextAfter != "" && (len(page.Items) == 0 || page.NextAfter != page.Items[len(page.Items)-1].DefinitionID) {
		return Page{}, catalog.Fail("workflow_unavailable", nil)
	}
	return page, nil
}

func (c *Client) Verify(ctx context.Context, owner, id string) error {
	// get_definition also returns the descriptor. Never persist or forward it.
	var result Summary
	if err := c.call(ctx, owner, "get_definition", map[string]string{"definition_id": id}, &result); err != nil {
		return err
	}
	if result.DefinitionID != id {
		return catalog.Fail("workflow_unavailable", nil)
	}
	return nil
}

func (c *Client) call(ctx context.Context, owner, tool string, input, out any) error {
	return c.Call(ctx, owner, tool, input, "", out)
}

// Call sends exactly one operation. Delegated commands use the same key on recovery.
// Only server-selected tool names and endpoints are accepted by the application.
func (c *Client) Call(ctx context.Context, owner, tool string, input any, requestKey string, out any) error {
	if c == nil {
		return catalog.Fail("workflow_unconfigured", nil)
	}
	timeout := 8 * time.Second
	if tool == "assemble_clip" {
		timeout = 20 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	limit := int64(4 << 20)
	if tool == "get_resource" {
		limit = 12 << 20
	}
	if c.managed != nil {
		return c.callManaged(ctx, owner, tool, input, requestKey, limit, out)
	}
	if c.tokens[owner] == "" {
		return catalog.Fail("workflow_unauthorized", nil)
	}
	// Standalone mode has one SDK session per operation, isolating credentials.
	auth := &transport{token: c.tokens[owner], limit: limit}
	httpClient := &http.Client{
		Timeout:       timeout,
		Transport:     auth,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "media_app", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: c.endpoint, HTTPClient: httpClient, DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		return auth.failure()
	}
	defer session.Close()
	item := map[string]any{"input": input}
	if requestKey != "" {
		item["request_key"] = requestKey
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: tool, Arguments: map[string]any{"items": []any{item}},
	})
	if err != nil || result == nil {
		return auth.failure()
	}
	raw, err := json.Marshal(result.StructuredContent)
	var batch struct {
		Results []workflowResult `json:"results"`
	}
	if err != nil || json.Unmarshal(raw, &batch) != nil || len(batch.Results) != 1 {
		return auth.failure()
	}
	return batch.Results[0].decode(out, result.IsError)
}

type workflowResult struct {
	Code string          `json:"code"`
	Data json.RawMessage `json:"data"`
}

func (row workflowResult) decode(out any, failed bool) error {
	switch row.Code {
	case "not_found", "invalid_input", "revision_conflict", "request_conflict", "definition_conflict", "not_published", "invalid_graph", "not_ready", "resource_unavailable", "job_not_cancellable":
		return catalog.Fail(row.Code, nil)
	case "forbidden", "unauthorized":
		return catalog.Fail("workflow_unauthorized", nil)
	}
	if failed || row.Code != "" || string(row.Data) == "null" || json.Unmarshal(row.Data, out) != nil {
		return catalog.Fail("workflow_unavailable", nil)
	}
	return nil
}

type transport struct {
	token  string
	denied atomic.Bool
	limit  int64
}

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	request := req.Clone(req.Context())
	request.Header.Set("Authorization", "Bearer "+t.token)
	resp, err := http.DefaultTransport.RoundTrip(request)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		t.denied.Store(true)
	}
	resp.Body = http.MaxBytesReader(nil, resp.Body, t.limit)
	return resp, nil
}

// Keep raw upstream messages and transport errors out of user-visible results.
func (t *transport) failure() error {
	if t.denied.Load() {
		return catalog.Fail("workflow_unauthorized", nil)
	}
	return catalog.Fail("workflow_unavailable", nil)
}
