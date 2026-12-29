package production

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	d "media_app/app/biz/domain/production"
	"media_app/app/biz/shared/catalog"
)

type object = map[string]any
type resource struct {
	ID         string `json:"resource_id"`
	Job        string `json:"job_id"`
	Definition string `json:"definition_id"`
	MIME       string `json:"mime_type"`
	Content    string `json:"content_base64"`
}
type job struct {
	ID      string            `json:"job_id"`
	Version string            `json:"version_id"`
	Status  string            `json:"status"`
	Inputs  map[string]string `json:"inputs"`
	Outputs map[string]string `json:"outputs"`
}
type definition struct {
	ID     string `json:"definition_id"`
	Digest string `json:"digest"`
	Key    string `json:"key"`
	Root   string `json:"root_message"`
}

var upstream = catalog.Fail("workflow_unavailable", nil)

func (s *Service) Start(ctx context.Context) {
	go func() {
		for ctx.Err() == nil {
			found, err := s.tick(ctx)
			if err != nil && ctx.Err() == nil {
				slog.Warn("production queue", "cause_type", fmt.Sprintf("%T", err))
			}
			if !found || err != nil {
				select {
				case <-ctx.Done():
					return
				case <-time.After(450 * time.Millisecond):
				}
			}
		}
	}()
}
func (s *Service) tick(ctx context.Context) (bool, error) {
	o, p, err := s.Store.Claim(ctx)
	if err != nil || o == "" {
		return false, err
	}
	waiting, err := s.advance(ctx, o, &p)
	if err != nil {
		p.Error = "workflow_unavailable"
		var failure *catalog.Failure
		if errors.As(err, &failure) {
			p.Error = failure.Code
		}
		if p.Status == "cancelling" {
			p.Status = "cancel_failed"
		} else {
			p.Status = "failed"
		}
	} else if waiting {
		return true, s.Store.Delay(ctx, o, p)
	}
	_, err = s.Store.Save(ctx, o, p)
	// A user can cancel between submission and recording the upstream reply.
	// Never let a late callback replace the newer revision or lose a known Job.
	if err != nil && p.Kind == "production" {
		current, getErr := s.Store.Get(ctx, o, p.ID, 0)
		if getErr == nil && (current.Status == "cancelling" || current.Status == "cancelled") {
			for i, shot := range p.Shots {
				if shot.Job != "" && current.Shots[i].Job == "" {
					current.Shots[i].Job = shot.Job
					current.Status = "cancelling"
				}
			}
			if current.Status == "cancelling" {
				_, err = s.Store.Save(ctx, o, current)
			}
		}
	}
	return true, err
}
func (s *Service) advance(ctx context.Context, o string, p *d.Project) (bool, error) {
	call := func(name string, in any, key string, out any) error {
		if key != "" {
			key = "production:" + p.ID + ":" + key
		}
		return s.Workflow.Call(ctx, o, name, in, key, out)
	}
	if p.Kind == "admission" {
		var def definition
		method := "create_definition"
		if p.Registration.Descriptor != "" {
			method = "register_definition"
		}
		if err := call(method, p.Registration, "admission", &def); err != nil {
			return false, err
		}
		if uuid.Validate(def.ID) != nil || def.Digest == "" || def.Key != p.Registration.Key || def.Root != p.Registration.Root {
			return false, upstream
		}
		var actual definition
		if err := call("get_definition", object{"definition_id": def.ID}, "", &actual); err != nil {
			return false, err
		}
		if def != actual {
			return false, stale
		}
		p.Definition = def.ID
		p.Digest = def.Digest
		p.Status = "registered"
		return false, nil
	}
	if p.Status == "cancelling" {
		for _, shot := range p.Shots {
			if shot.Job == "" || shot.Output != "" {
				continue
			}
			var j job
			in := object{"job_id": shot.Job}
			if err := call("get_job", in, "", &j); err != nil {
				return false, err
			}
			switch j.Status {
			case "succeeded", "failed", "cancelled":
				continue
			}
			if err := call("cancel_job", in, "cancel:"+shot.Job, &j); err != nil {
				return false, err
			}
		}
		p.Status = "cancelled"
		return false, nil
	}
	p.Status = "processing"
	for i := range p.Shots {
		shot := &p.Shots[i]
		if shot.Output != "" {
			continue
		}
		key := fmt.Sprintf("%d:%d:", i, shot.Attempt)
		if shot.Version == "" {
			var source resource
			if err := call("get_resource", object{"resource_id": shot.Source}, "", &source); err != nil {
				return false, err
			}
			if source.ID != shot.Source || source.Definition != shot.Definition {
				return false, catalog.Fail("input_changed", nil)
			}
			var graph struct {
				ID       string `json:"workflow_id"`
				Revision int64  `json:"revision"`
			}
			node := object{"key": "shot", "inputs": []any{}, "binding": "local", "capability": shot.Capability, "definition_id": shot.Definition}
			if err := call("create_workflow_draft", object{"name": fmt.Sprintf("%s · 镜头 %d", p.Name, i+1), "nodes": []object{node}}, key+"draft", &graph); err != nil {
				return false, err
			}
			if uuid.Validate(graph.ID) != nil || graph.Revision != 1 {
				return false, upstream
			}
			shot.Workflow = graph.ID
			var release struct {
				Version string `json:"version_id"`
				ID      string `json:"workflow_id"`
			}
			if err := call("publish_workflow", object{"workflow_id": graph.ID, "expected_revision": graph.Revision}, key+"publish", &release); err != nil {
				return false, err
			}
			if release.ID != graph.ID || uuid.Validate(release.Version) != nil {
				return false, upstream
			}
			shot.Version = release.Version
			return false, nil
		}
		var j job
		if shot.Job == "" {
			if err := call("submit_job", object{"version_id": shot.Version, "inputs": object{"image": shot.Source}}, key+"submit", &j); err != nil {
				return false, err
			}
			if uuid.Validate(j.ID) != nil || j.Version != shot.Version || j.Inputs["image"] != shot.Source {
				return false, upstream
			}
			shot.Job = j.ID
			return false, nil
		}
		if err := call("get_job", object{"job_id": shot.Job}, "", &j); err != nil {
			return false, err
		}
		if j.ID != shot.Job || j.Version != shot.Version || j.Inputs["image"] != shot.Source {
			return false, upstream
		}
		switch j.Status {
		case "queued", "running", "waiting":
			return true, nil
		case "succeeded":
			if uuid.Validate(j.Outputs["image"]) != nil {
				return false, upstream
			}
			shot.Output = j.Outputs["image"]
			return false, nil
		default:
			return false, catalog.Fail("job_failed", nil)
		}
	}
	if p.Definition == "" {
		var def definition
		in := object{"key": "production_clip", "root_message": "production.Clip", "fields": []d.Field{{Name: "title", Number: 1, Type: "string"}}}
		if err := call("create_definition", in, "clip_definition", &def); err != nil {
			return false, err
		}
		if uuid.Validate(def.ID) != nil || def.Key != "production_clip" {
			return false, upstream
		}
		p.Definition = def.ID
		return false, nil
	}
	shots := []object{}
	for _, v := range p.Shots {
		shots = append(shots, object{"resource_id": v.Output, "caption": v.Caption, "seconds": v.Seconds})
	}
	var video resource
	key := fmt.Sprintf("clip:%d", p.Approval)
	if err := call("assemble_clip", object{"name": p.Name, "shots": shots, "definition_id": p.Definition}, key, &video); err != nil {
		return false, err
	}
	if video.MIME != "video/mp4" || video.Definition != p.Definition || uuid.Validate(video.ID) != nil || uuid.Validate(video.Job) != nil {
		return false, upstream
	}
	var retained resource
	if err := call("retain_resource", object{"resource_id": video.ID, "reference": p.ID + ":" + key}, key+":retain", &retained); err != nil {
		return false, err
	}
	if retained.ID != video.ID {
		return false, upstream
	}
	p.Video = video.ID
	p.Assembly = video.Job
	p.Status = "review"
	return false, nil
}

// The browser can request only a resource recorded on this owner's project revision.
type Preview struct {
	ID       string `json:"project_id"`
	Revision int64  `json:"revision"`
	Resource string `json:"resource_id"`
	Trace    bool   `json:"trace,omitempty"`
}

func (s *Service) Preview(ctx context.Context, o string, q Preview) (any, error) {
	p, err := s.Get(ctx, o, Lookup{q.ID, q.Revision})
	if err != nil {
		return nil, err
	}
	allowed := p.Video == q.Resource
	for _, shot := range p.Shots {
		allowed = allowed || shot.Output == q.Resource || shot.Source == q.Resource
	}
	if !allowed || q.Resource == "" {
		return nil, catalog.Fail("not_found", nil)
	}
	if q.Trace {
		var out object
		err = s.Workflow.Call(ctx, o, "trace_resource", object{"resource_id": q.Resource, "direction": "upstream"}, "", &out)
		return out, err
	}
	var r resource
	if err = s.Workflow.Call(ctx, o, "get_resource", object{"resource_id": q.Resource, "include_content": true}, "", &r); err != nil {
		return nil, err
	}
	if r.ID != q.Resource || r.Content == "" {
		return nil, upstream
	}
	switch r.MIME {
	case "image/png", "image/jpeg", "image/gif", "video/mp4":
		return r, nil
	}
	return nil, upstream
}
