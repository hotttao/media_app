package production

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	d "media_app/app/biz/domain/production"
	"media_app/app/biz/service/assets"
	"media_app/app/biz/shared/catalog"
)

type Source interface {
	CurrentResource(context.Context, string, string, string, int) (string, error)
}
type Remote interface {
	Call(context.Context, string, string, any, string, any) error
}
type Service struct {
	Store    d.Repository
	Assets   *assets.Service
	Source   Source
	Workflow Remote
}

var (
	invalid = catalog.Fail("invalid_input", nil)
	stale   = catalog.Fail("revision_conflict", nil)
	state   = catalog.Fail("project_state_conflict", nil)
)

type Plan struct {
	Name  string  `json:"name"`
	Brief string  `json:"brief"`
	Shots []Input `json:"shots"`
}
type Input struct {
	Asset      string `json:"asset_id"`
	Caption    string `json:"caption,omitempty"`
	Seconds    int    `json:"seconds,omitempty"`
	Capability string `json:"capability,omitempty"`
	Version    string `json:"version_id,omitempty"`
}

func clean(s string, n int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= n && !strings.ContainsAny(s, "\x00\r\n")
}

func (s *Service) Plan(ctx context.Context, o string, in Plan) (d.Project, error) {
	p := d.Project{Kind: "production", Name: strings.TrimSpace(in.Name), Brief: strings.TrimSpace(in.Brief), Status: "draft"}
	if !clean(p.Name, 64) || p.Brief == "" || len(p.Brief) > 4096 || len(in.Shots) == 0 || len(in.Shots) > 6 {
		return p, invalid
	}
	lines := strings.FieldsFunc(p.Brief, func(r rune) bool { return strings.ContainsRune("。！？!?.；;\n\r", r) })
	duration := 0
	for i, x := range in.Shots {
		asset, err := s.Assets.Get(ctx, o, assets.GetAsset{AssetID: x.Asset})
		if err != nil {
			return p, err
		}
		rid, err := s.Source.CurrentResource(ctx, o, x.Asset, "main", 0)
		if err != nil {
			return p, catalog.Fail("missing_photo", nil)
		}
		if x.Seconds == 0 {
			x.Seconds = 3
		}
		if x.Caption == "" {
			x.Caption = asset.Name
			if len(lines) > i && strings.TrimSpace(lines[i]) != "" {
				x.Caption = strings.TrimSpace(lines[i])
			}
			x.Caption = string([]rune(x.Caption)[:min(40, utf8.RuneCountInString(x.Caption))])
		}
		if !clean(x.Caption, 40) || x.Seconds < 1 || x.Seconds > 5 {
			return p, invalid
		}
		if x.Version != "" {
			if uuid.Validate(x.Version) != nil {
				return p, invalid
			}
			x.Capability = "release"
		} else if x.Capability == "" {
			x.Capability = "builtin.copy"
			if strings.Contains(x.Caption, "黑白") {
				x.Capability = "builtin.grayscale"
			} else if strings.Contains(x.Caption, "特写") {
				x.Capability = "builtin.crop"
			}
		} else if !slices.Contains([]string{"builtin.copy", "builtin.crop", "builtin.grayscale", "builtin.flip"}, x.Capability) {
			return p, invalid
		}
		duration += x.Seconds
		p.Shots = append(p.Shots, d.Shot{Asset: asset.AssetID.String(), Name: asset.Name, Revision: asset.Revision, Definition: asset.DefinitionID.String(), Source: rid, Caption: x.Caption, Seconds: x.Seconds, Capability: x.Capability, Version: x.Version, Attempt: 1})
	}
	p.Roles = []d.Role{
		{Name: "编剧", Note: fmt.Sprintf("将简报拆成 %d 个镜头，逐镜确认字幕。", len(in.Shots))},
		{Name: "导演", Note: fmt.Sprintf("按镜头顺序剪辑，共 %d 秒。", duration)},
		{Name: "摄影美术", Note: "主体等比展示，背景虚化，交替推近与拉远。"},
		{Name: "资产", Note: "按镜头固定资产修订和原图，批准前再次核对。"},
		{Name: "剪辑调色", Note: "合成 540 × 960 竖屏静音短片，24 帧每秒。"},
		{Name: "制片协调", Note: "等待确认，批准前不提交任务。"},
	}
	return s.Store.Save(ctx, o, p)
}

type Review struct {
	ID         string `json:"project_id"`
	Expected   int64  `json:"expected_revision"`
	Action     string `json:"action"`
	Confirm    bool   `json:"confirm"`
	Shot       int    `json:"shot,omitempty"`
	Caption    string `json:"caption,omitempty"`
	Capability string `json:"capability,omitempty"`
}

func (s *Service) Review(ctx context.Context, o string, in Review) (d.Project, error) {
	p, err := s.Store.Get(ctx, o, in.ID, 0)
	if err != nil {
		return p, err
	}
	if !in.Confirm {
		return p, invalid
	}
	if p.Revision != in.Expected {
		return p, stale
	}
	if p.Kind != "production" {
		return p, state
	}
	switch in.Action {
	case "approve":
		if p.Status != "draft" {
			return p, state
		}
		for _, shot := range p.Shots {
			if shot.Output != "" {
				continue
			}
			a, err := s.Assets.Get(ctx, o, assets.GetAsset{AssetID: shot.Asset})
			if err != nil {
				return p, err
			}
			rid, err := s.Source.CurrentResource(ctx, o, shot.Asset, "main", 0)
			if err != nil || rid != shot.Source || a.Revision != shot.Revision {
				return p, catalog.Fail("input_changed", nil)
			}
		}
		p.Status = "approved"
		p.Approval = p.Revision
	case "accept":
		if p.Status != "review" || p.Video == "" {
			return p, state
		}
		p.Status = "delivered"
	case "rework":
		if p.Status != "review" && p.Status != "failed" && p.Status != "draft" {
			return p, state
		}
		if in.Shot < 1 || in.Shot > len(p.Shots) || !clean(in.Caption, 40) {
			return p, invalid
		}
		shot := &p.Shots[in.Shot-1]
		shot.Caption = in.Caption
		if in.Capability != "" {
			if !slices.Contains([]string{"builtin.copy", "builtin.crop", "builtin.grayscale", "builtin.flip"}, in.Capability) {
				return p, invalid
			}
			shot.Capability = in.Capability
			shot.Version = ""
			shot.Workflow = ""
		}
		shot.Output = ""
		shot.Job = ""
		shot.Attempt++
		p.Video = ""
		p.Assembly = ""
		p.Status = "draft"
		p.Approval = 0
	case "cancel":
		switch p.Status {
		case "draft", "review":
			p.Status = "cancelled"
		case "processing", "approved", "failed", "cancel_failed":
			p.Status = "cancelling"
		default:
			return p, state
		}
	case "retry":
		if p.Status != "failed" || p.Approval == 0 {
			return p, state
		}
		if p.Error == "job_failed" {
			for i := range p.Shots {
				if p.Shots[i].Job != "" && p.Shots[i].Output == "" {
					p.Shots[i].Job = ""
					p.Shots[i].Attempt++
				}
			}
		}
		p.Status = "approved"
	default:
		return p, invalid
	}
	p.Error = ""
	return s.Store.Save(ctx, o, p)
}

type Lookup struct {
	ID       string `json:"project_id"`
	Revision int64  `json:"revision,omitempty"`
}

func (s *Service) Get(ctx context.Context, o string, q Lookup) (d.Project, error) {
	return s.Store.Get(ctx, o, q.ID, q.Revision)
}

type List struct {
	Kind  string `json:"kind"`
	Limit int    `json:"limit,omitempty"`
	After string `json:"after,omitempty"`
}
type Page struct {
	Items []d.Summary `json:"items"`
	After string      `json:"next_after,omitempty"`
}

func (s *Service) List(ctx context.Context, o string, q List) (Page, error) {
	if q.Limit == 0 {
		q.Limit = 20
	}
	if q.Limit < 1 || q.Limit > 50 || q.After != "" && uuid.Validate(q.After) != nil || !slices.Contains([]string{"production", "research", "admission"}, q.Kind) {
		return Page{}, invalid
	}
	items, err := s.Store.List(ctx, o, q.Kind, q.After, q.Limit+1)
	if err != nil {
		return Page{}, err
	}
	if len(items) > q.Limit {
		return Page{items[:q.Limit], items[q.Limit-1].ID}, nil
	}
	return Page{Items: items}, nil
}

// VerifySelections checks chosen publications before opening the write transaction.
// Workflow checks again against the immutable resource when accepting a Job.
func (s *Service) VerifySelections(ctx context.Context, o string, q Plan) error {
	if len(q.Shots) < 1 || len(q.Shots) > 6 {
		return invalid
	}
	for _, shot := range q.Shots {
		if shot.Version == "" {
			continue
		}
		if uuid.Validate(shot.Version) != nil {
			return invalid
		}
		a, err := s.Assets.Get(ctx, o, assets.GetAsset{AssetID: shot.Asset})
		if err != nil {
			return err
		}
		var item struct {
			ID         string `json:"version_id"`
			Definition string `json:"definition_id"`
			Status     string `json:"status"`
		}
		if err := s.Workflow.Call(ctx, o, "get_workflow_release", object{"version_id": shot.Version}, "", &item); err != nil {
			return err
		}
		if item.ID != shot.Version || !strings.EqualFold(a.DefinitionID.String(), item.Definition) || item.Status != "published" {
			return catalog.Fail("release_unavailable", nil)
		}
	}
	return nil
}
