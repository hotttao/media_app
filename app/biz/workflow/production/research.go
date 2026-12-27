package production

import (
	"context"
	"slices"

	d "media_app/app/biz/domain/production"
	"media_app/app/biz/service/assets"
	"media_app/app/biz/shared/catalog"
)

type Research struct {
	Name       string `json:"name"`
	URL        string `json:"profile_url"`
	Device     string `json:"device"`
	Authorized bool   `json:"authorized"`
}

func (s *Service) Research(ctx context.Context, o string, q Research) (d.Project, error) {
	if !clean(q.Name, 120) || !clean(q.Device, 96) || !q.Authorized || !d.ValidSource(q.URL) {
		return d.Project{}, invalid
	}
	return s.Store.Save(ctx, o, d.Project{Kind: "research", Status: "collecting", Name: q.Name, ProfileURL: q.URL, Device: q.Device})
}

type Append struct {
	ID         string     `json:"project_id"`
	Revision   int64      `json:"expected_revision"`
	Device     string     `json:"device"`
	Checkpoint string     `json:"checkpoint"`
	Next       string     `json:"next,omitempty"`
	Samples    []d.Sample `json:"samples"`
}

func (s *Service) Append(ctx context.Context, o string, q Append) (d.Project, error) {
	p, err := s.Store.Get(ctx, o, q.ID, 0)
	if err != nil {
		return p, err
	}
	if p.Kind != "research" || p.Status != "collecting" {
		return p, state
	}
	if p.Revision != q.Revision || p.Device != q.Device || p.Checkpoint != q.Checkpoint {
		return p, stale
	}
	if len(q.Samples) < 1 || len(q.Samples) > 50 || len(q.Next) > 256 {
		return p, invalid
	}
	if q.Next != "" && (q.Checkpoint == q.Next || slices.Contains(p.Seen, q.Next)) {
		p.Status = "paused"
		p.Error = "checkpoint_loop"
		return s.Store.Save(ctx, o, p)
	}
	ids := map[string]bool{}
	for _, item := range p.Samples {
		ids[item.ID] = true
	}
	for _, item := range q.Samples {
		if !d.ValidSample(item) {
			return p, invalid
		}
		if ids[item.ID] {
			continue
		}
		ids[item.ID] = true
		p.Samples = append(p.Samples, item)
	}
	if len(p.Samples) > 500 {
		return p, catalog.Fail("project_too_large", nil)
	}
	p.Seen = append(p.Seen, p.Checkpoint)
	p.Checkpoint = q.Next
	if q.Next == "" {
		p.Status = "collected"
	}
	return s.Store.Save(ctx, o, p)
}

type Decision struct {
	ID         string   `json:"project_id"`
	Expected   int64    `json:"expected_revision"`
	Action     string   `json:"action"`
	Confirm    bool     `json:"confirm"`
	Definition string   `json:"definition_id,omitempty"`
	Fields     []string `json:"fields,omitempty"`
}

func (s *Service) ResearchDecision(ctx context.Context, o string, q Decision) (d.Project, error) {
	p, err := s.Store.Get(ctx, o, q.ID, 0)
	if err != nil {
		return p, err
	}
	if p.Kind != "research" || !q.Confirm {
		return p, invalid
	}
	if p.Revision != q.Expected {
		return p, stale
	}
	switch q.Action {
	case "pause":
		if p.Status != "collecting" {
			return p, state
		}
		p.Status = "paused"
	case "resume":
		if p.Status != "paused" {
			return p, state
		}
		p.Error = ""
		p.Status = "collecting"
	case "freeze":
		if p.Status != "collected" || len(p.Samples) == 0 {
			return p, state
		}
		p.Findings = d.Findings(p.Samples)
		p.Status = "review"
	case "reject":
		if p.Status != "review" {
			return p, state
		}
		p.Status = "rejected"
	case "cancel":
		if !slices.Contains([]string{"collecting", "paused", "collected", "review"}, p.Status) {
			return p, state
		}
		p.Status = "cancelled"
	case "accept":
		if p.Status != "review" || q.Definition == "" || len(q.Fields) == 0 {
			return p, state
		}
		data := map[string]any{}
		for _, item := range p.Findings {
			if slices.Contains(q.Fields, item.Field) {
				data[item.Field] = item.Value
			}
		}
		if len(data) != len(q.Fields) {
			return p, invalid
		}
		asset, err := s.Assets.Save(ctx, o, assets.SaveAsset{DefinitionID: q.Definition, Name: p.Name, Profile: data})
		if err != nil {
			return p, err
		}
		p.Accepted = q.Fields
		p.Definition = q.Definition
		p.Asset = asset.AssetID.String()
		p.Status = "accepted"
	default:
		return p, invalid
	}
	return s.Store.Save(ctx, o, p)
}
