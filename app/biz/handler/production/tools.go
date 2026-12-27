package production

import (
	"context"
	"encoding/json"

	"media_app/app/biz/shared/catalog"
	"media_app/app/biz/shared/client/definitions"
	w "media_app/app/biz/workflow/production"
)

func Tools(s *w.Service, remote *definitions.Client) []catalog.Tool {
	plan := catalog.Define("plan_production", "Plan a silent vertical clip from 1-6 assets with main photos. Each shot supports caption, 1-5 seconds, an existing version_id or builtin.copy, builtin.crop, builtin.flip or builtin.grayscale. Planning never submits a Job.", true, s.Plan)
	plan.Preflight = func(ctx context.Context, o string, raw json.RawMessage) error {
		var q w.Plan
		if json.Unmarshal(raw, &q) != nil {
			return catalog.Fail("invalid_input", nil)
		}
		return s.VerifySelections(ctx, o, q)
	}
	decision := catalog.Define("review_research", "Pause, resume, freeze a complete sample, reject, cancel or accept explicitly selected fields into an accessible persona definition. Confirm the expected revision.", true, s.ResearchDecision)
	decision.Preflight = func(ctx context.Context, o string, raw json.RawMessage) error {
		var q w.Decision
		if json.Unmarshal(raw, &q) != nil {
			return catalog.Fail("invalid_input", nil)
		}
		if q.Action != "accept" {
			return nil
		}
		schema, err := remote.Describe(ctx, o, q.Definition)
		if err != nil {
			return err
		}
		fields := map[string]bool{}
		for _, f := range schema.Fields {
			fields[f.Name] = f.Type == "string" && !f.Repeated
		}
		for _, name := range q.Fields {
			if !fields[name] {
				return catalog.Fail("field_not_declared", nil)
			}
		}
		return nil
	}
	return []catalog.Tool{
		catalog.Define("register_asset_definition", "Queue a verified Protobuf declaration. Supply fields or descriptor_set (base64), not both. Poll get_project for the registered UUID.", true, s.Register),
		catalog.Define("retry_asset_registration", "Resume a failed registration with its original operation key.", true, s.RetryRegistration),
		plan,
		catalog.Define("review_production", "Confirm approve, accept, cancel, retry, or rework one shot (1-based shot and new caption). Approval freezes the selected local operations and current image resources.", true, s.Review),
		catalog.Define("start_research", "Start an authorized sample manifest for an HTTPS profile and a named device. No sign-in cookies or query parameters.", true, s.Research),
		catalog.Define("append_research_page", "Add up to 50 observed video signals at the current checkpoint. Signals: personality, background, clothing, opening, categories. Omit next on the final page.", true, s.Append),
		decision,
		catalog.Define("list_projects", "List authorized production, admission or research projects, newest first. Limit 1–50.", false, s.List),
		catalog.Define("get_project", "Get a project or one immutable historical revision.", false, s.Get),
		catalog.Define("preview_project_resource", "Read a project resource or set trace=true for upstream edges across Jobs.", false, s.Preview),
	}
}
