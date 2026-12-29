package production

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"
	d "media_app/app/biz/domain/production"
)

type memory struct {
	d.Repository
	p d.Project
}

func (m *memory) Get(_ context.Context, _, _ string, _ int64) (d.Project, error) {
	p := m.p
	p.Shots = append([]d.Shot(nil), p.Shots...)
	return p, nil
}
func (m *memory) Save(_ context.Context, _ string, p d.Project) (d.Project, error) {
	p.Revision++
	m.p = p
	return p, nil
}

func TestProjectReview(t *testing.T) {
	ctx := context.Background()
	a := d.Shot{Job: "a", Version: "v", Workflow: "wa", Output: "first", Attempt: 1}
	b := d.Shot{Job: "b", Output: "second", Attempt: 1}
	m := &memory{p: d.Project{Kind: "production", Revision: 5, Approval: 1, Video: "v", Assembly: "assembled", Status: "review", Shots: []d.Shot{a, b}}}
	s := Service{Store: m}
	q := Review{Action: "rework", Expected: 5, Shot: 1, Caption: "新分镜", Capability: "builtin.flip"}
	if _, err := s.Review(ctx, "owner", q); err != invalid {
		t.Fatal(err)
	}
	q.Confirm = true
	p, err := s.Review(ctx, "owner", q)
	if err != nil || p.Shots[0].Attempt != 2 || p.Shots[0].Output != "" || p.Shots[0].Job != "" || p.Shots[0].Version != "" || p.Shots[1] != b || p.Approval != 0 || p.Video != "" || p.Assembly != "" || p.Status != "draft" {
		t.Fatal(p, err)
	}
	if _, err = s.Review(ctx, "owner", q); err != stale {
		t.Fatal(err)
	}
	q.Expected = p.Revision
	q.Action = "cancel"
	p, err = s.Review(ctx, "owner", q)
	if err != nil || p.Status != "cancelled" {
		t.Fatal(p, err)
	}
	q.Action = "approve"
	q.Expected = p.Revision
	if _, err = s.Review(ctx, "owner", q); err != state {
		t.Fatal(err)
	}
}

type upstreamCall func(string, string, any) error

func (f upstreamCall) Call(_ context.Context, _ string, method string, _ any, key string, out any) error {
	return f(method, key, out)
}
func TestSubmissionRecovery(t *testing.T) {
	v, r, j := uuid.NewString(), uuid.NewString(), uuid.NewString()
	p := d.Project{ID: "abc", Kind: "production", Status: "approved", Approval: 4, Shots: []d.Shot{{Source: r, Version: v, Attempt: 2}}}
	var keys []string
	lost := errors.New("unknown response")
	s := Service{Workflow: upstreamCall(func(method, key string, out any) error {
		if method != "submit_job" {
			t.Fatal(method)
		}
		keys = append(keys, key)
		if len(keys) == 1 {
			return lost
		}
		data, _ := json.Marshal(job{ID: j, Version: v, Inputs: map[string]string{"image": r}})
		return json.Unmarshal(data, out)
	})}
	if _, err := s.advance(context.Background(), "owner", &p); err != lost || p.Shots[0].Job != "" {
		t.Fatal(err, p)
	}
	if _, err := s.advance(context.Background(), "owner", &p); err != nil || p.Shots[0].Job != j || !reflect.DeepEqual(keys, []string{"production:abc:0:2:submit", "production:abc:0:2:submit"}) {
		t.Fatal(err, keys)
	}
}

func TestResearchControls(t *testing.T) {
	ctx := context.Background()
	m := &memory{p: d.Project{Kind: "research", Revision: 2, Device: "device", Status: "collecting", Checkpoint: "page2", Seen: []string{"page1"}}}
	s := Service{Store: m}
	if _, err := s.Research(ctx, "owner", Research{Name: "x", Device: "device", URL: "https://example.org"}); err != invalid {
		t.Fatal(err)
	}
	q := Append{Revision: 2, Device: "wrong", Checkpoint: "page2", Next: "page1", Samples: []d.Sample{{}}}
	if _, err := s.Append(ctx, "owner", q); err != stale {
		t.Fatal(err)
	}
	q.Device = "device"
	p, err := s.Append(ctx, "owner", q)
	if err != nil || p.Status != "paused" || p.Error != "checkpoint_loop" || len(p.Samples) != 0 {
		t.Fatal(err, p)
	}
	m.p.Status = "review"
	m.p.Findings = []d.Finding{{Field: "opening", Value: "hello"}}
	for _, fields := range [][]string{{"unknown"}, {"opening", "opening"}} {
		_, err := s.ResearchDecision(ctx, "owner", Decision{Expected: p.Revision, Action: "accept", Confirm: true, Definition: "id", Fields: fields})
		if err != invalid {
			t.Fatal(err)
		}
	}
}

func TestProductionCreatesNewDraftBeforePublishing(t *testing.T) {
	graph, version := uuid.NewString(), uuid.NewString()
	p := d.Project{ID: "abc", Kind: "production", Status: "approved", Approval: 1, Shots: []d.Shot{{Source: "image", Definition: "def", Attempt: 2}}}
	var calls []string
	s := Service{Workflow: upstreamCall(func(method, key string, out any) error {
		calls = append(calls, method+" "+key)
		var result any
		switch method {
		case "get_resource":
			result = resource{ID: "image", Definition: "def"}
		case "create_workflow_draft":
			result = object{"workflow_id": graph, "revision": 1}
		case "publish_workflow":
			result = object{"workflow_id": graph, "version_id": version}
		default:
			t.Fatal(method)
		}
		data, err := json.Marshal(result)
		if err != nil {
			return err
		}
		return json.Unmarshal(data, out)
	})}
	want := []string{"get_resource ", "create_workflow_draft production:abc:0:2:draft", "publish_workflow production:abc:0:2:publish"}
	if _, err := s.advance(context.Background(), "owner", &p); err != nil || !reflect.DeepEqual(calls, want) || p.Shots[0].Workflow != graph || p.Shots[0].Version != version {
		t.Fatal(err, calls, p)
	}
}
