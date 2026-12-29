package catalogmcp

import (
	"context"
	"log/slog"
	"os"
	"regexp"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/google/uuid"

	"media_app/app/biz/service/servicepanel"
	nap "media_infra/pkg/server-sdk"
)

const panelPath = "/api/app/service-panels/"

var validService = regexp.MustCompile(`^[A-Za-z0-9_-]{1,256}$`)
var validDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (a *webAPI) registerServicePanels(h *server.Hertz) {
	h.GET(panelPath+":service", a.panel(false))
	h.GET(panelPath+":service/bundle.js", a.panel(true))
	a.registerWorkflow(h)
}

func (a *webAPI) panelPolicy(c *app.RequestContext, service string) (principal, nap.PanelTrust, bool) {
	p, ok := a.productUser(c, "session_expired")
	c.Header("Cache-Control", "private, no-store")
	c.Header("Cross-Origin-Resource-Policy", "same-origin")
	if !ok {
		return p, nap.PanelTrust{}, false
	}
	// A classic script tag may not include Origin. Other localhost ports
	// are same-site, yet are not entitled to embed a product bundle.
	switch string(c.Request.Header.Peek("Sec-Fetch-Site")) {
	case "", "same-origin", "none":
	default:
		webError(c, 403, "forbidden")
		return p, nap.PanelTrust{}, false
	}
	if !validService.MatchString(service) {
		webError(c, 400, "invalid_request")
		return p, nap.PanelTrust{}, false
	}
	mode, restricted := a.platform.Access(p.owner)
	if mode == "disabled" {
		webError(c, 503, "panel_unavailable")
		return p, nap.PanelTrust{}, false
	}
	p.readOnly = p.readOnly || restricted
	policy, problem := servicepanel.Policy(os.Getenv("PANEL_TRUST_FILE"), service, p.readOnly)
	if problem != nil {
		c.JSON(problem.Status, problem)
		return p, nap.PanelTrust{}, false
	}
	return p, policy, true
}

func (a *webAPI) panel(bundle bool) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		service := c.Param("service")
		p, policy, ok := a.panelPolicy(c, service)
		if !ok {
			return
		}
		path := panelPath + service
		target := string(c.Request.Header.RequestURI())
		digest, phase := "", "manifest"
		if bundle {
			phase = "bundle"
			digest = strings.TrimPrefix(target, path+"/bundle.js?sha256=")
			path += "/bundle.js?sha256=" + digest
		}
		if target != path || bundle && !validDigest.MatchString(digest) || len(c.Request.Body()) != 0 {
			webError(c, 400, "invalid_request")
			return
		}
		requestID := uuid.NewString()
		c.Header("X-Request-ID", requestID)
		artifact, script, err := a.platform.ServicePanel(ctx, p.owner, policy, digest)
		code, reason := "ok", ""
		if err != nil {
			problem := servicepanel.UpstreamFailure(err, true)
			code, reason = problem.Code, problem.Reason
			c.JSON(problem.Status, problem)
		} else if bundle {
			c.Data(200, "application/javascript; charset=utf-8", script)
		} else {
			c.JSON(200, map[string]any{
				"service": service, "panel": policy.Panel, "plugin": policy.Plugin,
				"hostApi": policy.HostAPI, "actions": policy.Actions,
				"version": artifact.Version, "sha256": artifact.SHA256,
				"bundlePath": path + "/bundle.js?sha256=" + artifact.SHA256,
			})
		}
		if artifact.SHA256 == "" {
			artifact.SHA256 = digest
		}
		slog.InfoContext(ctx, "service panel", "request_id", requestID, "service", service, "plugin", policy.Plugin, "phase", phase, "version", artifact.Version, "sha256", artifact.SHA256, "code", code, "reason", reason)
	}
}
