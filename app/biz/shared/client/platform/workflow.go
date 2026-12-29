package platform

import (
	"context"
	"errors"
	"net/http"

	"media_app/app/biz/shared/catalog"
	nap "media_infra/pkg/server-sdk"
)

var errNoAccess = errors.New("platform operation unavailable for user")

// ServicePanel and WorkflowRequest use the same mapping as Relay without
// provisioning an agent workspace. The product may be opened before any chat.
func (c *Connection) ServicePanel(ctx context.Context, owner string, trust nap.PanelTrust, digest string) (nap.PanelArtifact, []byte, error) {
	u, ok := c.byOwner[owner]
	if !ok {
		return nap.PanelArtifact{}, nil, errNoAccess
	}
	return c.client.ServicePanel(ctx, u.ExternalID, u.DisplayName, trust, digest)
}

func (c *Connection) WorkflowRequest(ctx context.Context, owner string, write bool, body []byte, maxResponse int64) ([]byte, error) {
	u, ok := c.byOwner[owner]
	if !ok || write && u.ReadOnly {
		return nil, errNoAccess
	}
	return c.client.SaaS(ctx, u.ExternalID, u.DisplayName, "media-workflow", "catalog", body, maxResponse)
}

func (c *Connection) WorkflowCatalog(ctx context.Context, owner string, write bool, body []byte, maxResponse int64) ([]byte, error) {
	data, err := c.WorkflowRequest(ctx, owner, write, body, maxResponse)
	if errors.Is(err, errNoAccess) {
		return nil, catalog.Fail("workflow_unauthorized", nil)
	}
	if err == nil {
		return data, nil
	}
	switch nap.ErrorStatus(err) {
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, catalog.Fail("workflow_unauthorized", nil)
	default:
		return nil, catalog.Fail("workflow_unavailable", nil)
	}
}
