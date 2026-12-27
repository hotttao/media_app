package catalogmcp

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"media_app/app/biz/shared/catalog"
	nap "media_infra/pkg/server-sdk"
)

// PlatformOwner is an operator-approved mapping for one managed external ID.
type PlatformOwner struct {
	Owner    string
	ReadOnly bool
}

type platformAuth struct {
	verifier *nap.CallerVerifier
	users    map[string]principal
}

// NewWithPlatform accepts platform statements alongside standalone Bearers.
// Keep authorization independent of user-supplied workspace, agent and session headers.
func NewWithPlatform(name string, credentials auth, executor Executor, tools []catalog.Tool, verifier *nap.CallerVerifier, owners map[string]PlatformOwner, servers ...*OAuth) (http.Handler, error) {
	if verifier == nil || len(owners) == 0 {
		return nil, errors.New("missing platform verifier or managed users")
	}
	platform := &platformAuth{verifier: verifier, users: make(map[string]principal, len(owners))}
	for id, user := range owners {
		if id == "" || strings.TrimSpace(id) != id || user.Owner == "" || strings.TrimSpace(user.Owner) != user.Owner ||
			len(user.Owner) > 128 || strings.ContainsAny(user.Owner, "\x00\n\r") {
			return nil, errors.New("invalid managed user mapping")
		}
		platform.users[id] = principal{owner: user.Owner, readOnly: user.ReadOnly}
	}
	return newHandler(name, credentials, executor, tools, platform, servers...)
}

func (p *platformAuth) authenticate(ctx context.Context, header http.Header) (principal, bool) {
	if p == nil {
		return principal{}, false
	}
	c, err := p.verifier.Verify(ctx, header)
	if err != nil || c.ExternalID == "" {
		return principal{}, false
	}
	user, ok := p.users[c.ExternalID]
	return user, ok
}
