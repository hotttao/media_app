package assets

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"strconv"

	model "media_app/app/biz/domain/assets"
	policy "media_app/app/biz/policy/assets"
	"media_app/app/biz/shared/catalog"
)

type Gateway interface {
	Verify(context.Context, string, string) error
	Call(ctx context.Context, owner, name string, input any, requestKey string, out any) error
}
type ResourceRepository interface {
	Repository
	BeginAdmission(context.Context, string, model.Admission) (string, error)
	PlanRetention(context.Context, string, string, string, string) error
	RecordRetention(context.Context, string, string) error
	PendingReleases(context.Context) ([]model.PendingRelease, error)
	Released(context.Context, model.PendingRelease) error
	AcceptAdmission(context.Context, string, string) (model.ResourceUse, error)
	Resources(context.Context, string, string, bool, int64, int) ([]model.ResourceUse, error)
	OwnsResource(context.Context, string, string, string) (bool, error)
}
type ResourceService struct {
	Repo     ResourceRepository
	Workflow Gateway
}

type Position struct {
	AssetID          string `json:"asset_id"`
	ExpectedRevision int64  `json:"expected_revision"`
	Role             string `json:"role,omitempty"`
	Ordinal          int    `json:"ordinal,omitempty"`
}
type Upload struct {
	Position
	Data string `json:"data_base64"`
	Mime string `json:"mime_type"`
}
type Admit struct {
	Position
	ResourceID string `json:"resource_id"`
}

type Resource struct {
	EvidenceKind string `json:"evidence_kind,omitempty"`
	ResourceID   string `json:"resource_id"`
	DefinitionID string `json:"definition_id"`
	JobID        string `json:"job_id,omitempty"`
	Name         string `json:"name"`
	Mime         string `json:"mime_type"`
	Content      string `json:"content_base64,omitempty"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
}
type Preview struct {
	Mime string `json:"mime_type"`
	Data string `json:"data_base64"`
}
type ResourcePage struct {
	Items     []model.ResourceUse `json:"items"`
	NextAfter string              `json:"next_after"`
}
type ListResources struct {
	AssetID string `json:"asset_id"`
	History bool   `json:"history,omitempty"`
	After   string `json:"after,omitempty"`
	Limit   *int   `json:"limit,omitempty"`
}
type ResourceRequest struct {
	AssetID    string `json:"asset_id"`
	ResourceID string `json:"resource_id"`
}
type TraceRequest struct {
	ResourceRequest
	Direction string `json:"direction,omitempty"`
	Depth     int    `json:"depth,omitempty"`
}
type Edge struct {
	JobID      string `json:"job_id"`
	Node       string `json:"node_key"`
	InputPort  string `json:"input_port"`
	OutputPort string `json:"output_port"`
	Input      string `json:"input_resource_id"`
	Output     string `json:"output_resource_id"`
}
type Trace struct {
	Resources []Resource `json:"resources"`
	Edges     []Edge     `json:"edges"`
	Truncated bool       `json:"truncated"`
}

func validImage(data, mime string) bool {
	if len(data) > base64.StdEncoding.EncodedLen(1<<20) {
		return false
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(data)
	if err != nil || len(raw) > 1<<20 {
		return false
	}
	conf, format, err := image.DecodeConfig(bytes.NewReader(raw))
	return err == nil && mime == "image/"+format && conf.Width > 0 && conf.Height > 0 && conf.Width <= 12000000/conf.Height
}

func (s ResourceService) Upload(ctx context.Context, owner string, in Upload) error {
	if !validImage(in.Data, in.Mime) {
		return catalog.Fail("invalid_image", nil)
	}
	if in.Role == "" {
		in.Role = "main"
	}
	return s.prepare(ctx, owner, in.Position, "upload:", "", in.Data, in)
}
func (s ResourceService) Admit(ctx context.Context, owner string, in Admit) error {
	id, ok := policy.ID(in.ResourceID)
	if !ok {
		return catalog.Fail("invalid_input", nil)
	}
	if in.Role == "" {
		in.Role = "closeup"
	}
	return s.prepare(ctx, owner, in.Position, "admit:", id.String(), "", in)
}

// A2 and A3 use the same persisted admission identity across lost responses.
// No local asset transaction is held while waiting for workflow.
func (s ResourceService) prepare(ctx context.Context, owner string, p Position, prefix, resource, data string, input any) error {
	if !model.ValidPosition(p.Role, p.Ordinal) || p.ExpectedRevision < 1 || catalog.RequestKey(ctx) == "" {
		return catalog.Fail("invalid_input", nil)
	}
	a, err := New(s.Repo).Get(ctx, owner, GetAsset{AssetID: p.AssetID})
	if err != nil {
		return err
	}
	if a.Revision != p.ExpectedRevision {
		return catalog.Fail("revision_conflict", nil)
	}
	if err := s.Workflow.Verify(ctx, owner, a.DefinitionID.String()); err != nil {
		return err
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(raw)
	id, err := s.Repo.BeginAdmission(ctx, owner, model.Admission{AssetID: a.AssetID.String(), ExpectedRevision: p.ExpectedRevision, Role: p.Role, Ordinal: p.Ordinal, RequestKey: prefix + catalog.RequestKey(ctx), Digest: hex.EncodeToString(sum[:])})
	if err != nil {
		return err
	}
	def := a.DefinitionID.String()
	if data != "" {
		var imported Resource
		if err := s.Workflow.Call(ctx, owner, "import_resource", map[string]string{"definition_id": def, "content_base64": data}, "upload:"+id, &imported); err != nil {
			return err
		}
		if _, ok := policy.ID(imported.ResourceID); !ok || imported.DefinitionID != def {
			return catalog.Fail("workflow_unavailable", nil)
		}
		resource = imported.ResourceID
	}
	var checked Resource
	if err := s.Workflow.Call(ctx, owner, "get_resource", map[string]string{"resource_id": resource}, "", &checked); err != nil {
		return err
	}
	if checked.ResourceID != resource || checked.DefinitionID != def {
		return catalog.Fail("resource_mismatch", nil)
	}
	if _, ok := policy.ID(checked.JobID); data == "" && !ok {
		return catalog.Fail("generated_resource_required", nil)
	}
	if err := s.Repo.PlanRetention(ctx, owner, id, resource, checked.JobID); err != nil {
		return err
	}
	var retained Resource
	if err := s.Workflow.Call(ctx, owner, "retain_resource", map[string]string{"resource_id": resource, "reference": id}, "retain:"+id, &retained); err != nil {
		return err
	}
	if retained.ResourceID != resource || retained.DefinitionID != def {
		return catalog.Fail("workflow_unavailable", nil)
	}
	return s.Repo.RecordRetention(ctx, owner, id)
}

func (s ResourceService) List(ctx context.Context, owner string, in ListResources) (ResourcePage, error) {
	var page ResourcePage
	before := int64(math.MaxInt64)
	_, limit, ok := policy.Pagination("", in.Limit)
	if in.After != "" {
		var err error
		before, err = strconv.ParseInt(in.After, 10, 64)
		if err != nil || before < 1 {
			ok = false
		}
	}
	if !ok {
		return page, catalog.Fail("invalid_input", nil)
	}
	if _, err := New(s.Repo).Get(ctx, owner, GetAsset{AssetID: in.AssetID}); err != nil {
		return page, err
	}
	items, err := s.Repo.Resources(ctx, owner, in.AssetID, in.History, before, limit+1)
	if err != nil {
		return page, err
	}
	if len(items) > limit {
		items = items[:limit]
		page.NextAfter = strconv.FormatInt(items[limit-1].Revision, 10)
	}
	page.Items = items
	return page, nil
}

func (s ResourceService) authorize(ctx context.Context, owner string, in ResourceRequest) error {
	_, a := policy.ID(in.AssetID)
	_, b := policy.ID(in.ResourceID)
	if !a || !b {
		return catalog.Fail("invalid_input", nil)
	}
	owned, err := s.Repo.OwnsResource(ctx, owner, in.AssetID, in.ResourceID)
	if err != nil {
		return err
	}
	if !owned {
		return catalog.Fail("not_found", nil)
	}
	return nil
}
func (s ResourceService) Preview(ctx context.Context, owner string, in ResourceRequest) (Preview, error) {
	if err := s.authorize(ctx, owner, in); err != nil {
		return Preview{}, err
	}
	var r Resource
	if err := s.Workflow.Call(ctx, owner, "get_resource", map[string]any{"resource_id": in.ResourceID, "include_content": true}, "", &r); err != nil {
		return Preview{}, err
	}
	if r.ResourceID != in.ResourceID || !validImage(r.Content, r.Mime) {
		return Preview{}, catalog.Fail("workflow_unavailable", nil)
	}
	return Preview{Mime: r.Mime, Data: r.Content}, nil
}
func (s ResourceService) Trace(ctx context.Context, owner string, in TraceRequest) (Trace, error) {
	if err := s.authorize(ctx, owner, in.ResourceRequest); err != nil {
		return Trace{}, err
	}
	if in.Direction == "" {
		in.Direction = "both"
	}
	if in.Depth == 0 {
		in.Depth = 4
	}
	if in.Depth < 1 || in.Depth > 32 || in.Direction != "both" && in.Direction != "upstream" && in.Direction != "downstream" {
		return Trace{}, catalog.Fail("invalid_input", nil)
	}
	var trace Trace
	if err := s.Workflow.Call(ctx, owner, "trace_resource", map[string]any{"resource_id": in.ResourceID, "direction": in.Direction, "depth": in.Depth}, "", &trace); err != nil {
		return Trace{}, err
	}
	visible := map[string]bool{}
	for i, r := range trace.Resources {
		trace.Resources[i].Content = ""
		visible[r.ResourceID] = true
	}
	if !visible[in.ResourceID] {
		return Trace{}, catalog.Fail("not_found", nil)
	}
	edges := []Edge{}
	for _, e := range trace.Edges {
		if visible[e.Input] && visible[e.Output] {
			edges = append(edges, e)
		}
	}
	trace.Edges = edges
	return trace, nil
}

type ListOutputs struct {
	AssetID string `json:"asset_id"`
	After   string `json:"after,omitempty"`
	Limit   *int   `json:"limit,omitempty"`
}
type OutputPage struct {
	Items     []Resource `json:"items"`
	NextAfter string     `json:"next_after"`
}

func (s ResourceService) Outputs(ctx context.Context, owner string, in ListOutputs) (OutputPage, error) {
	var p OutputPage
	_, size, ok := policy.Pagination(in.After, in.Limit)
	if !ok {
		return p, catalog.Fail("invalid_input", nil)
	}
	a, err := New(s.Repo).Get(ctx, owner, GetAsset{AssetID: in.AssetID})
	if err != nil {
		return p, err
	}
	if err := s.Workflow.Verify(ctx, owner, a.DefinitionID.String()); err != nil {
		return p, err
	}
	input := map[string]any{"definition_id": a.DefinitionID.String(), "limit": size}
	if in.After != "" {
		input["after"] = in.After
	}
	if err := s.Workflow.Call(ctx, owner, "list_resources", input, "", &p); err != nil {
		return OutputPage{}, err
	}
	items := []Resource{}
	for _, r := range p.Items {
		if r.JobID != "" && r.DefinitionID == a.DefinitionID.String() {
			r.Content = ""
			items = append(items, r)
		}
	}
	p.Items = items
	return p, nil
}

// Reconcile only expired business decisions. A late retain response is resolved
// by replaying its original operation before releasing that exact reference.
func (s ResourceService) Reconcile(ctx context.Context) error {
	items, err := s.Repo.PendingReleases(ctx)
	if err != nil {
		return err
	}
	for _, item := range items {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		input := map[string]string{"resource_id": item.ResourceID, "reference": item.AdmissionID}
		if item.State == "retaining" {
			var retained Resource
			if err := s.Workflow.Call(ctx, item.Owner, "retain_resource", input, "retain:"+item.AdmissionID, &retained); err != nil || retained.ResourceID != item.ResourceID {
				continue
			}
		}
		var result struct {
			Released bool `json:"released"`
		}
		if err := s.Workflow.Call(ctx, item.Owner, "release_resource", input, "release:"+item.AdmissionID, &result); err != nil || !result.Released {
			continue
		}
		if err := s.Repo.Released(ctx, item); err != nil {
			return err
		}
	}
	return nil
}
