package discovery

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	d "media_app/app/biz/domain/discovery"
	policy "media_app/app/biz/policy/assets"
	"media_app/app/biz/shared/catalog"
)

type Query struct {
	ScopeIDs []string `json:"scope_ids"`
	Purpose  string   `json:"purpose"`
	AssetID  string   `json:"asset_id,omitempty"`
	MaxDepth int      `json:"max_depth,omitempty"`
	MaxNodes int      `json:"max_nodes,omitempty"`
	Limit    *int     `json:"limit,omitempty"`
	After    string   `json:"after,omitempty"`
}
type Result struct {
	Items      []d.Candidate `json:"items"`
	NextAfter  string        `json:"next_after"`
	Truncated  bool          `json:"truncated"`
	Unverified bool          `json:"unverified"`
}

func cursor(owner string, q Query, epoch int64, offset int) string {
	q.After = ""
	raw, _ := json.Marshal([]any{owner, q, epoch, offset})
	return fmt.Sprintf("%d.%x", offset, sha256.Sum256(raw))
}
func (s Service) Discover(ctx context.Context, owner string, q Query) (Result, error) {
	var p Result
	_, size, sizeOK := policy.Pagination("", q.Limit)
	ids, ok := policy.ScopeIDs(q.ScopeIDs)
	if q.MaxNodes == 0 {
		q.MaxNodes = 64
	}
	if q.MaxDepth == 0 {
		q.MaxDepth = 4
	}
	if !sizeOK || !ok || len(ids) > 16 || q.MaxNodes < len(ids) || q.MaxNodes > 128 || q.MaxDepth < 1 || q.MaxDepth > 8 || !named(q.Purpose) || q.AssetID != "" && !valid(q.AssetID) {
		return p, invalid
	}
	sort.Strings(ids)
	q.ScopeIDs = ids
	epoch, err := s.Repo.DiscoveryEpoch(ctx, owner)
	if err != nil {
		return p, err
	}
	offset := 0
	if q.After != "" {
		n, _, _ := strings.Cut(q.After, ".")
		offset, err = strconv.Atoi(n)
		if err != nil || offset < 1 || q.After != cursor(owner, q, epoch, offset) {
			return p, catalog.Fail("stale_cursor", nil)
		}
	}
	targets, err := s.Repo.StartTargets(ctx, owner, ids)
	if err != nil {
		return p, err
	}
	if len(targets) != len(ids) {
		return p, catalog.Fail("not_found", nil)
	}
	if q.AssetID != "" {
		a, ok, err := s.Repo.FindAsset(ctx, owner, uuid.MustParse(q.AssetID))
		if err != nil {
			return p, err
		}
		if !ok {
			return p, catalog.Fail("not_found", nil)
		}
		targets = append(targets, d.Target{Kind: "asset", ID: q.AssetID, Label: a.Name})
		if len(targets) > q.MaxNodes {
			return p, invalid
		}
	}
	targets, p.Truncated, err = s.expand(ctx, owner, q, targets)
	if err != nil {
		return p, err
	}
	rows, err := s.Repo.Discover(ctx, owner, q.Purpose, ids, targets, offset, size+1, p.Truncated)
	if err != nil {
		return p, err
	}
	if len(rows) > size {
		rows = rows[:size]
		p.NextAfter = cursor(owner, q, epoch, offset+size)
	}
	// A slow authority must not turn a partial response into evidence of absence.
	p.Items = []d.Candidate{}
	check, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	for _, c := range rows {
		if c.SubjectKind == "workflow" {
			var release Release
			err := s.Workflow.Call(check, owner, "get_workflow_release", map[string]string{"version_id": c.Version}, "", &release)
			var f *catalog.Failure
			if errors.As(err, &f) && (f.Code == "not_found" || f.Code == "workflow_unauthorized" || f.Code == "forbidden") {
				p.Unverified = true
				continue
			}
			if err != nil {
				p.Unverified = true
			} else if release.WorkflowID != c.SubjectID || release.VersionID != c.Version {
				p.Unverified = true
				continue
			} else {
				c.Verification = release.Status
			}
		} else {
			c.Verification = "asset"
		}
		p.Items = append(p.Items, c)
	}
	return p, nil
}
func (s Service) expand(ctx context.Context, owner string, q Query, targets []d.Target) ([]d.Target, bool, error) {
	seen := map[string]int{}
	for i, t := range targets {
		seen[t.Key()] = i
	}
	frontier := targets
	for depth := 0; len(frontier) > 0; depth++ {
		next, err := s.Repo.NextTargets(ctx, owner, q.Purpose, frontier, q.MaxNodes+1)
		if err != nil {
			return nil, false, err
		}
		frontier = nil
		for _, t := range next {
			i, known := seen[t.Key()]
			if known && targets[i].Rank <= t.Rank && (!t.Expand || targets[i].Expand) {
				continue
			}
			if depth >= q.MaxDepth || (!known && len(targets) >= q.MaxNodes) {
				return targets, true, nil
			}
			if known {
				t.Rank = min(t.Rank, targets[i].Rank)
				t.Expand = t.Expand || targets[i].Expand
				targets[i] = t
			} else {
				seen[t.Key()] = len(targets)
				targets = append(targets, t)
			}
			frontier = append(frontier, t)
		}
	}
	return targets, false, nil
}
