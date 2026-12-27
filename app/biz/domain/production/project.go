package production

import (
	"context"
	"time"
)

type Shot struct {
	Asset      string `json:"asset_id"`
	Name       string `json:"name"`
	Revision   int64  `json:"asset_revision"`
	Definition string `json:"definition_id"`
	Source     string `json:"source"`
	Caption    string `json:"caption"`
	Seconds    int    `json:"seconds"`
	Capability string `json:"capability"`
	Workflow   string `json:"workflow_id,omitempty"`
	Version    string `json:"version_id,omitempty"`
	Job        string `json:"job_id,omitempty"`
	Output     string `json:"output,omitempty"`
	Attempt    int    `json:"attempt"`
}

type Role struct {
	Name string `json:"name"`
	Note string `json:"note"`
}

type Sample struct {
	ID      string            `json:"video_id"`
	URL     string            `json:"url"`
	Likes   int               `json:"likes"`
	Signals map[string]string `json:"signals"`
}
type Finding struct {
	Field    string   `json:"field"`
	Value    string   `json:"value"`
	Evidence []string `json:"evidence"`
}

type Field struct {
	Name     string `json:"name"`
	Number   int    `json:"number"`
	Type     string `json:"type"`
	Repeated bool   `json:"repeated"`
}
type Declaration struct {
	Key        string  `json:"key"`
	Root       string  `json:"root_message"`
	Fields     []Field `json:"fields,omitempty"`
	Descriptor string  `json:"descriptor_set,omitempty"`
}
type Project struct {
	ID           string       `json:"project_id"`
	Kind         string       `json:"kind"`
	Revision     int64        `json:"revision"`
	Status       string       `json:"status"`
	Name         string       `json:"name"`
	Created      time.Time    `json:"created_at"`
	Updated      time.Time    `json:"updated_at"`
	Error        string       `json:"error,omitempty"`
	Brief        string       `json:"brief,omitempty"`
	Roles        []Role       `json:"roles,omitempty"`
	Shots        []Shot       `json:"shots,omitempty"`
	Approval     int64        `json:"approval_revision,omitempty"`
	Video        string       `json:"video_id,omitempty"`
	Assembly     string       `json:"assembly_job_id,omitempty"`
	Definition   string       `json:"definition_id,omitempty"`
	Digest       string       `json:"digest,omitempty"`
	Registration *Declaration `json:"registration,omitempty"`
	ProfileURL   string       `json:"profile_url,omitempty"`
	Device       string       `json:"device,omitempty"`
	Checkpoint   string       `json:"checkpoint,omitempty"`
	Seen         []string     `json:"seen,omitempty"`
	Samples      []Sample     `json:"samples,omitempty"`
	Findings     []Finding    `json:"findings,omitempty"`
	Accepted     []string     `json:"accepted,omitempty"`
	Asset        string       `json:"asset_id,omitempty"`
}

type Summary struct {
	ID       string    `json:"project_id"`
	Revision int64     `json:"revision"`
	Name     string    `json:"name"`
	Kind     string    `json:"kind"`
	Updated  time.Time `json:"updated_at"`
	Status   string    `json:"status"`
}
type Repository interface {
	Get(context.Context, string, string, int64) (Project, error)
	List(context.Context, string, string, string, int) ([]Summary, error)
	Save(context.Context, string, Project) (Project, error)
	Claim(context.Context) (string, Project, error)
	Delay(context.Context, string, Project) error
}
