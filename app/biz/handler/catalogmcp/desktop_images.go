package catalogmcp

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"media_app/app/biz/shared/catalog"
	"media_app/app/biz/shared/client/definitions"
	"media_app/app/biz/workflow/desktopimage"
)

const imagesPath = "/api/app/desktop-images"

// One pending review per product session. Editing in another tab, logout or
// expiry invalidates the old approval. Identical retries keep the request key.
type imageReview struct {
	token string
	order desktopimage.Order
}

func (s *webSessions) review(id [32]byte, replacement *imageReview) *imageReview {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, ok := s.active[id]
	if !ok || !s.now().Before(current.expires) {
		return nil
	}
	if replacement != nil {
		current.review = replacement
		s.active[id] = current
	}
	return current.review
}

func imageQuery(query string, options bool) (mode, after string, ok bool) {
	for part := range strings.SplitSeq(query, "&") {
		key, value, _ := strings.Cut(part, "=")
		switch {
		case key == "after" && after == "" && len(value) == 36:
			after = value
		case options && key == "mode" && mode == "" && (value == desktopimage.Manual || value == desktopimage.Auto):
			mode = value
		default:
			return "", "", false
		}
	}
	if mode == "" {
		mode = desktopimage.Manual
	}
	return mode, after, true
}

// Legacy clients omit mode. An explicit null or empty value is never consent.
func imageFields(body []byte, fields map[string]any, mode *string) bool {
	*mode = desktopimage.Manual
	fields["mode"] = &mode
	return decodeFields(body, fields, "mode") && mode != nil &&
		(*mode == desktopimage.Manual || *mode == desktopimage.Auto)
}

func (a *webAPI) registerDesktopImages(h *server.Hertz) {
	service := desktopimage.Service{Workflow: definitions.Managed(a.platform.WorkflowCatalog)}
	// Product routes alone can prepare and confirm. Do not put these in the
	// app MCP tools, the agent relay, or the workflow plugin's action table.
	for _, r := range []struct{ method, path string }{
		{"GET", ""}, {"POST", "/review"}, {"GET", "/jobs"}, {"POST", "/jobs"}, {"GET", "/jobs/:id"}, {"POST", "/jobs/:id/cancel"},
	} {
		h.Handle(r.method, imagesPath+r.path, func(ctx context.Context, c *app.RequestContext) {
			p, session, ok := a.productSession(c, "session_expired")
			if !ok {
				return
			}
			c.Header("Cross-Origin-Resource-Policy", "same-origin")
			switch string(c.Request.Header.Peek("Sec-Fetch-Site")) {
			case "", "same-origin", "none":
			default:
				webError(c, 403, "forbidden")
				return
			}
			access, restricted := a.platform.Access(p.owner)
			if access == "disabled" {
				webError(c, 503, "workflow_unconfigured")
				return
			}
			readOnly := p.readOnly || restricted
			if !c.IsGet() {
				if readOnly {
					webError(c, 403, "forbidden")
					return
				}
				if !webJSON(c, 64<<10) {
					return
				}
			}
			raw, query, has := strings.Cut(string(c.Request.Header.RequestURI()), "?")
			id := c.Param("id")
			mode, after := desktopimage.Manual, ""
			if has {
				mode, after, ok = imageQuery(query, r.path == "")
			}
			if raw != imagesPath+strings.Replace(r.path, ":id", id, 1) || strings.ContainsAny(raw, "%\\") ||
				has && (!ok || !c.IsGet() || r.path != "" && r.path != "/jobs") || c.IsGet() && len(c.Request.Body()) > 0 {
				webError(c, 400, "invalid_request")
				return
			}
			var result any
			var err error
			switch r.method + " " + r.path {
			case "GET ":
				result, err = service.Options(ctx, p.owner, mode, after, readOnly)
			case "GET /jobs":
				result, err = service.History(ctx, p.owner, after)
			case "GET /jobs/:id":
				var job desktopimage.Job
				job, err = service.Get(ctx, p.owner, id)
				job.ReadOnly = readOnly
				result = job
			case "POST /review":
				var o desktopimage.Order
				if !imageFields(c.Request.Body(), map[string]any{"request_key": &o.Key, "prompt": &o.Prompt, "images": &o.Images}, &o.Mode) {
					webError(c, 400, "invalid_request")
					return
				}
				var review desktopimage.Review
				review, err = service.Prepare(ctx, p.owner, &o)
				if err == nil {
					review.Confirmation = rand.Text()
					if a.sessions.review(session, &imageReview{review.Confirmation, o}) == nil {
						webError(c, 401, "session_expired")
						return
					}
					result = review
				}
			case "POST /jobs":
				var token string
				var confirmed bool
				if !imageFields(c.Request.Body(), map[string]any{"confirmed": &confirmed, "confirmation": &token}, &mode) || !confirmed {
					webError(c, 400, "confirmation_required")
					return
				}
				pending := a.sessions.review(session, nil)
				if pending == nil || pending.token != token || pending.order.Mode != mode {
					webError(c, 409, "review_expired")
					return
				}
				result, err = service.Submit(ctx, p.owner, pending.order)
			case "POST /jobs/:id/cancel":
				var confirmed bool
				if !decodeFields(c.Request.Body(), map[string]any{"confirmed": &confirmed}) || !confirmed {
					webError(c, 400, "confirmation_required")
					return
				}
				result, err = service.Cancel(ctx, p.owner, id)
			}
			if err != nil {
				imageProblem(c, err)
				return
			}
			c.JSON(200, result)
		})
	}
}

func imageProblem(c *app.RequestContext, err error) {
	var failure *catalog.Failure
	if errors.As(err, &failure) {
		switch failure.Code {
		case "workflow_unauthorized":
			webError(c, 403, failure.Code)
			return
		case "not_found", "desktop_not_configured", "resource_unavailable":
			webError(c, 404, failure.Code)
			return
		case "request_conflict", "definition_mismatch", "job_not_cancellable", "evidence_unavailable":
			webError(c, 409, failure.Code)
			return
		case "invalid_input":
			webError(c, 400, failure.Code)
			return
		}
	}
	webError(c, 503, "workflow_unavailable")
}
