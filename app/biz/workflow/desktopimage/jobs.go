package desktopimage

import (
	"context"
	"fmt"
	"slices"

	"media_app/app/biz/shared/catalog"
)

type Job struct {
	Mode     string   `json:"mode"`
	ReadOnly bool     `json:"read_only,omitempty"`
	ID       string   `json:"job_id"`
	Status   string   `json:"status"`
	Created  string   `json:"created_at"`
	Reason   string   `json:"error,omitempty"`
	Images   []string `json:"images"`
	Result   *Image   `json:"result,omitempty"`
}

type upstreamJob struct {
	ID      string            `json:"job_id"`
	Name    string            `json:"name"`
	Direct  bool              `json:"direct"`
	Status  string            `json:"status"`
	Error   string            `json:"error"`
	Created string            `json:"created_at"`
	Inputs  map[string]string `json:"inputs"`
	Outputs map[string]string `json:"outputs"`
	Steps   []struct {
		Capability string `json:"capability"`
		Binding    string `json:"binding"`
	} `json:"steps"`
}

func (j upstreamJob) project() (Job, bool) {
	if !validID(j.ID) || !j.Direct || len(j.Steps) != 1 || j.Steps[0].Capability != j.Name || len(j.Inputs) > maxImages {
		return Job{}, false
	}
	var mode string
	for name, m := range methods {
		if j.Name == m.capability && j.Steps[0].Binding == m.binding {
			mode = name
			break
		}
	}
	if mode == "" {
		return Job{}, false
	}
	switch j.Status {
	case "waiting", "running", "paused", "failed", "cancelled":
	case "succeeded":
		if !validID(j.Outputs["image"]) {
			return Job{}, false
		}
	default:
		return Job{}, false
	}
	out := Job{Mode: mode, ID: j.ID, Status: j.Status, Created: j.Created, Images: make([]string, len(j.Inputs))}
	for idx := range out.Images {
		id := j.Inputs[fmt.Sprintf("image_%02d", idx+1)]
		if !validID(id) {
			return Job{}, false
		}
		out.Images[idx] = id
	}
	switch j.Error {
	case "login_required", "payment_required", "confirmation_required", "result_unknown", "browser_unavailable", "upload_unknown", "delivery_unknown":
		out.Reason = j.Error
	}
	return out, true
}

func (s Service) Submit(ctx context.Context, owner string, o Order) (Job, error) {
	if _, err := s.verify(ctx, owner, &o, false); err != nil {
		return Job{}, err
	}
	var j upstreamJob
	err := s.Workflow.Call(ctx, owner, "invoke_workflow_capability", map[string]any{"capability": methods[o.Mode].capability, "inputs": o.Inputs}, "desktop-image:"+o.Key, &j)
	if err != nil {
		return Job{}, err
	}
	out, ok := j.project()
	if !ok || out.Mode != o.Mode || !slices.Equal(out.Images, o.Images) {
		return Job{}, unavailable()
	}
	return out, nil
}

func (s Service) History(ctx context.Context, owner, after string) (Page[Job], error) {
	if after != "" && !validID(after) {
		return Page[Job]{}, invalid()
	}
	var p Page[upstreamJob]
	if err := s.Workflow.Call(ctx, owner, "list_jobs", map[string]any{"limit": pageSize, "after": after}, "", &p); err != nil {
		return Page[Job]{}, err
	}
	if len(p.Items) > pageSize || p.Next != "" && (!validID(p.Next) || after == p.Next || len(p.Items) == 0 || p.Items[len(p.Items)-1].ID != p.Next) {
		return Page[Job]{}, unavailable()
	}
	out := Page[Job]{Next: p.Next, Items: []Job{}}
	for _, j := range p.Items {
		if row, ok := j.project(); ok {
			out.Items = append(out.Items, row)
		}
	}
	return out, nil
}

func (s Service) Get(ctx context.Context, owner, id string) (Job, error) {
	if !validID(id) {
		return Job{}, invalid()
	}
	var j upstreamJob
	if err := s.Workflow.Call(ctx, owner, "get_job", map[string]string{"job_id": id}, "", &j); err != nil {
		return Job{}, err
	}
	out, ok := j.project()
	if !ok || id != j.ID {
		return Job{}, catalog.Fail("not_found", nil)
	}
	if j.Status == "succeeded" {
		img, err := s.image(ctx, owner, j.Outputs["image"], true)
		if err != nil {
			return Job{}, err
		}
		if img.JobID != id || img.Evidence != methods[out.Mode].evidence {
			return Job{}, catalog.Fail("evidence_unavailable", nil)
		}
		out.Result = &img
	}
	return out, nil
}

func (s Service) Cancel(ctx context.Context, owner, id string) (Job, error) {
	prior, err := s.Get(ctx, owner, id)
	if err != nil {
		return Job{}, err
	}
	switch prior.Status {
	case "cancelled":
		return prior, nil
	case "waiting", "running", "paused":
	default:
		return Job{}, catalog.Fail("job_not_cancellable", nil)
	}
	var j upstreamJob
	if err = s.Workflow.Call(ctx, owner, "cancel_job", map[string]string{"job_id": id}, "desktop-cancel:"+id, &j); err != nil {
		return Job{}, err
	}
	out, ok := j.project()
	if !ok || out.Mode != prior.Mode || j.ID != id || j.Status != "cancelled" {
		return Job{}, unavailable()
	}
	return out, nil
}
