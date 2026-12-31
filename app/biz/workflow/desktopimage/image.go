// Package desktopimage coordinates a human-confirmed, single-step image job.
// All service operations are fixed here; no model-selected tool is exposed.
package desktopimage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"media_app/app/biz/shared/catalog"
)

const (
	Manual    = "manual"
	Auto      = "auto"
	maxImages = 4
	maxPrompt = 7500
	pageSize  = 50
)

// Only the product chooses the capability and queue. Never forward the mode
// as an image input or accept a client-selected binding.
var methods = map[string]struct {
	capability, binding, evidence string
}{
	Manual: {"chatgpt.image", "pull:chatgpt", "user_selection"},
	Auto:   {"chatgpt.image.auto", "pull:chatgpt-auto", "worker_generated"},
}

type Workflow interface {
	Call(context.Context, string, string, any, string, any) error
}

type Service struct {
	Workflow Workflow
}

type Inputs struct {
	Prompt string   `json:"prompt"`
	Images []string `json:"images"`
}

// Order lives only in the authenticated product session. File content is never retained.
type Order struct {
	Mode string
	Inputs
	Key        string
	Definition string
}

type Image struct {
	ID         string `json:"resource_id"`
	Definition string `json:"definition_id"`
	Name       string `json:"name"`
	MIME       string `json:"mime_type"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	Size       int    `json:"size"`
	SHA256     string `json:"sha256"`
	JobID      string `json:"job_id,omitempty"`
	Evidence   string `json:"evidence_kind,omitempty"`
	Content    []byte `json:"content_base64,omitempty"`
}

type Page[T any] struct {
	Items []T    `json:"items"`
	Next  string `json:"next_after,omitempty"`
}

type Options struct {
	Mode       string `json:"mode"`
	Binding    string `json:"binding"`
	Definition string `json:"definition_id"`
	ReadOnly   bool   `json:"read_only"`
	Page[Image]
}

type Review struct {
	Mode         string  `json:"mode"`
	Binding      string  `json:"binding"`
	Prompt       string  `json:"prompt"`
	References   []Image `json:"references"`
	Confirmation string  `json:"confirmation"`
}

func validID(s string) bool {
	id, err := uuid.Parse(s)
	return err == nil && id != uuid.Nil && id.String() == s
}

func invalid() error     { return catalog.Fail("invalid_input", nil) }
func unavailable() error { return catalog.Fail("workflow_unavailable", nil) }

func (s Service) signature(ctx context.Context, owner, mode string) (string, error) {
	m, ok := methods[mode]
	if !ok {
		return "", invalid()
	}
	var out struct {
		Items []struct {
			Key         string   `json:"key"`
			Binding     string   `json:"binding"`
			Definition  string   `json:"definition_id"`
			Ports       []string `json:"ports"`
			Output      string   `json:"output"`
			Video       string   `json:"video_definition_id"`
			Interactive bool     `json:"interactive_image"`
			Automatic   bool     `json:"automatic_image"`
			Constraints struct {
				Min      *int `json:"min_images"`
				Max      int  `json:"max_images"`
				Required bool `json:"prompt_required"`
				Limit    int  `json:"max_prompt_chars"`
			} `json:"image_inputs"`
		} `json:"items"`
	}
	if err := s.Workflow.Call(ctx, owner, "list_workflow_capabilities", map[string]any{"query": m.capability, "limit": 100}, "", &out); err != nil {
		return "", err
	}
	for _, v := range out.Items {
		c := v.Constraints
		if v.Key == m.capability && v.Binding == m.binding && v.Output == "image" && v.Video == "" &&
			v.Interactive == (mode == Manual) && v.Automatic == (mode == Auto) && validID(v.Definition) &&
			slices.Equal(v.Ports, []string{"images"}) && c.Min != nil && *c.Min == 0 && c.Max == maxImages && c.Required && c.Limit == maxPrompt {
			return v.Definition, nil
		}
	}
	return "", catalog.Fail("desktop_not_configured", nil)
}

func (i Image) valid() bool {
	return validID(i.ID) && validID(i.Definition) && (i.MIME == "image/png" || i.MIME == "image/jpeg") && i.Size > 0 && i.Size <= 1<<20 &&
		i.Width > 0 && i.Height > 0 && i.Width <= 12000000/i.Height
}

func (s Service) Options(ctx context.Context, owner, mode, after string, readOnly bool) (Options, error) {
	if after != "" && !validID(after) {
		return Options{}, invalid()
	}
	def, err := s.signature(ctx, owner, mode)
	if err != nil {
		return Options{}, err
	}
	var list Page[Image]
	if err = s.Workflow.Call(ctx, owner, "list_resources", map[string]any{"definition_id": def, "limit": pageSize, "after": after}, "", &list); err != nil {
		return Options{}, err
	}
	if len(list.Items) > pageSize || list.Next != "" && (!validID(list.Next) || list.Next == after || len(list.Items) == 0 || list.Items[len(list.Items)-1].ID != list.Next) {
		return Options{}, unavailable()
	}
	opt := Options{Mode: mode, Binding: methods[mode].binding, Definition: def, ReadOnly: readOnly, Page: Page[Image]{Items: []Image{}, Next: list.Next}}
	for _, i := range list.Items {
		if i.Definition == def && i.valid() {
			i.Content = nil
			opt.Items = append(opt.Items, i)
		}
	}
	return opt, nil
}

func (s Service) image(ctx context.Context, owner, id string, bytesRequired bool) (Image, error) {
	var i Image
	if err := s.Workflow.Call(ctx, owner, "get_resource", map[string]any{"resource_id": id, "include_content": bytesRequired}, "", &i); err != nil {
		return Image{}, err
	}
	if i.ID != id || !i.valid() {
		return Image{}, catalog.Fail("resource_unavailable", nil)
	}
	if bytesRequired {
		cfg, format, err := image.DecodeConfig(bytes.NewReader(i.Content))
		if err != nil || len(i.Content) != i.Size || i.MIME != "image/"+format || cfg.Width != i.Width || cfg.Height != i.Height ||
			fmt.Sprintf("%x", sha256.Sum256(i.Content)) != i.SHA256 {
			return Image{}, unavailable()
		}
	}
	return i, nil
}

// Prepare displays the exact immutable resources, in order, including repeated positions.
// Submit verifies the approval against the current signature and access to each resource.
func (s Service) verify(ctx context.Context, owner string, o *Order, preview bool) ([]Image, error) {
	if !validID(o.Key) || o.Images == nil || len(o.Images) > maxImages || !utf8.ValidString(o.Prompt) ||
		strings.TrimSpace(o.Prompt) == "" || strings.ContainsRune(o.Prompt, 0) || utf8.RuneCountInString(o.Prompt) > maxPrompt {
		return nil, invalid()
	}
	for _, id := range o.Images {
		if !validID(id) {
			return nil, invalid()
		}
	}
	def, err := s.signature(ctx, owner, o.Mode)
	if err != nil {
		return nil, err
	}
	if preview {
		o.Definition = def
	}
	if o.Definition != def {
		return nil, catalog.Fail("definition_mismatch", nil)
	}
	seen := map[string]Image{}
	refs := make([]Image, 0, len(o.Images))
	for _, id := range o.Images {
		i, ok := seen[id]
		if !ok {
			i, err = s.image(ctx, owner, id, preview)
			if err != nil {
				return nil, err
			}
			if i.Definition != def {
				return nil, catalog.Fail("definition_mismatch", nil)
			}
			seen[id] = i
		}
		refs = append(refs, i)
	}
	return refs, nil
}

func (s Service) Prepare(ctx context.Context, owner string, o *Order) (Review, error) {
	o.Prompt = strings.TrimSpace(o.Prompt)
	refs, err := s.verify(ctx, owner, o, true)
	if err != nil {
		return Review{}, err
	}
	return Review{Mode: o.Mode, Binding: methods[o.Mode].binding, Prompt: o.Prompt, References: refs}, nil
}
