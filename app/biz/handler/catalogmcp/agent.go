package catalogmcp

import (
	"context"
	"crypto/sha256"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/http1/resp"
	nap "media_infra/pkg/server-sdk"
)

// Agent access is restricted to the signed-in product session. A credential
// issued for the MCP endpoint does not grant access to the user's private chat.
func (a *webAPI) agentUser(c *app.RequestContext) (principal, bool) {
	return a.productUser(c, "unauthorized")
}

func (a *webAPI) productUser(c *app.RequestContext, expired string) (principal, bool) {
	p, _, ok := a.productSession(c, expired)
	return p, ok
}

func (a *webAPI) productSession(c *app.RequestContext, expired string) (principal, [32]byte, bool) {
	key, ok := webOrigin(c, !c.IsGet())
	if !ok {
		return principal{}, [32]byte{}, false
	}
	if a.sessions != nil && len(c.Request.Header.PeekAll("Authorization")) == 0 {
		raw := c.Cookie(key)
		if p, valid := a.sessions.lookup(raw, false); valid {
			return p, sha256.Sum256(raw), true
		}
	}
	webError(c, 401, expired)
	return principal{}, [32]byte{}, false
}

func (a *webAPI) me(_ context.Context, c *app.RequestContext) {
	p, ok := a.agentUser(c)
	if !ok {
		return
	}
	mode, restricted := a.platform.Access(p.owner)
	var agent any
	if mode != "disabled" {
		agent = "producer"
	}
	c.JSON(200, map[string]any{"owner": p.owner, "read_only": p.readOnly || restricted, "mode": mode, "agent": agent})
}

func (a *webAPI) agent(ctx context.Context, c *app.RequestContext) {
	p, ok := a.agentUser(c)
	if !ok {
		return
	}
	mode, restricted := a.platform.Access(p.owner)
	if restricted || p.readOnly {
		webError(c, 403, "forbidden")
		return
	}
	if mode == "disabled" {
		webError(c, 503, "agent_unconfigured")
		return
	}
	method := string(c.Method())
	if len(c.Request.Body()) > 0 && !webJSON(c, 2<<20) {
		return
	}
	// Use the original request target. Do not turn an encoded slash or a dot
	// segment into a valid credentialed endpoint by normalizing the path.
	raw, query, _ := strings.Cut(string(c.Request.Header.RequestURI()), "?")
	route, ok := strings.CutPrefix(raw, "/api/app/nap")
	if !ok || len(raw) > 2048 || len(query) > 2048 || strings.ContainsAny(route, "%\\") || strings.Contains(route, "..") {
		webError(c, 400, "invalid_request")
		return
	}
	timeout := 45 * time.Second
	if method == http.MethodPost && (route == "/workspaces/me/chat" || route == "/_proxy/agent/me/cp-reconnect") {
		timeout = 30 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	upstream, err := a.platform.Relay(ctx, p.owner, method, route, query, c.Request.Body())
	if err != nil {
		status := nap.ErrorStatus(err)
		// Upstream credential failures are not expired Media App sessions.
		if status == 401 {
			status = 502
		}
		c.JSON(status, map[string]string{"error": "制片 Agent 请求失败，请检查平台连接、角色配置和授权。"})
		return
	}
	defer upstream.Body.Close()
	for _, name := range []string{"Content-Type", "X-Accel-Buffering", "Content-Security-Policy"} {
		if value := upstream.Header.Get(name); value != "" {
			c.Header(name, value)
		}
	}
	c.SetStatusCode(upstream.StatusCode)
	mediaType, _, _ := mime.ParseMediaType(upstream.Header.Get("Content-Type"))
	if mediaType == "text/event-stream" {
		// SetBodyStream may buffer several events. Pass each read straight through
		// and release the upstream subscription on client disconnect.
		writer := resp.NewChunkedBodyWriter(&c.Response, c.GetWriter())
		c.Response.HijackWriter(writer)
		defer writer.Finalize()
		buf := make([]byte, 32<<10)
		for {
			n, readErr := upstream.Body.Read(buf)
			if n > 0 {
				if _, writeErr := writer.Write(buf[:n]); writeErr != nil || writer.Flush() != nil {
					return
				}
			}
			if readErr != nil {
				return
			}
		}
	}
	const limit = 64 << 20
	data, err := io.ReadAll(io.LimitReader(upstream.Body, limit+1))
	if err != nil || len(data) > limit {
		webError(c, 502, "bad_platform_response")
		return
	}
	c.Response.SetBodyRaw(data)
}
