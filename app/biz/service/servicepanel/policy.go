// Package servicepanel enforces the product's release and action approvals.
// No upstream URL, identity, panel or operation is selected by browser input.
package servicepanel

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"

	nap "media_infra/pkg/server-sdk"
)

const WorkflowService = "media-workflow"

type Failure struct {
	Status int    `json:"-"`
	Code   string `json:"code"`
	Reason string `json:"reason,omitempty"`
}

func fail(status int, code string) *Failure {
	return &Failure{Status: status, Code: code}
}

// Policy is read on every request. Replacing or revoking an approval does not
// depend on expiring a cached manifest or ending the user's chat session.
func Policy(path, service string, readOnly bool) (nap.PanelTrust, *Failure) {
	var zero nap.PanelTrust
	invalid := fail(503, "panel_unavailable")
	f, err := os.Open(path)
	if err != nil {
		return zero, invalid
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > 1<<20 || st.Mode().Perm()&0022 != 0 {
		return zero, invalid
	}
	data, err := io.ReadAll(io.LimitReader(f, 1<<20+1))
	if err != nil || len(data) > 1<<20 {
		return zero, invalid
	}
	var policies []nap.PanelTrust
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&policies) != nil || dec.Decode(new(any)) != io.EOF || policies == nil {
		return zero, invalid
	}
	seen := map[string]bool{}
	var found nap.PanelTrust
	for _, p := range policies {
		if seen[p.Service] || !p.Valid() {
			return zero, invalid
		}
		seen[p.Service] = true
		if p.Service == service {
			found = p
		}
	}
	if found.Service == "" {
		return zero, fail(404, "unavailable")
	}
	actions := make([]string, 0, len(found.Actions))
	for _, name := range found.Actions {
		if service == WorkflowService {
			op, known := operations[name]
			if !known || (readOnly && op.write) {
				continue
			}
		} else if readOnly {
			// An unfamiliar operation has no reviewed read classification.
			continue
		}
		actions = append(actions, name)
	}
	found.Actions = actions
	return found, nil
}

func UpstreamFailure(err error, panel bool) *Failure {
	switch nap.ErrorStatus(err) {
	case 403:
		return fail(403, "forbidden")
	case 404:
		return fail(404, "unavailable")
	case 409:
		if !panel {
			return fail(409, "workflow_conflict")
		}
		e := fail(409, "panel_conflict")
		switch {
		case errors.Is(err, nap.ErrPanelChanged):
			e.Reason = "version_changed"
		case errors.Is(err, nap.ErrPanelDigest):
			e.Reason = "digest_mismatch"
		case errors.Is(err, nap.ErrPanelConflict):
			e.Reason = "ownership_conflict"
		case errors.Is(err, nap.ErrPanelUnapproved):
			e.Reason = "unapproved"
		}
		return e
	case 408, 429, 503, 504:
		if panel {
			return fail(503, "panel_unavailable")
		}
		return fail(503, "workflow_unavailable")
	}
	return fail(502, "upstream_invalid")
}
