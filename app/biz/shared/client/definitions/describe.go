package definitions

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	"media_app/app/biz/shared/catalog"
)

const (
	maxFields     = 512
	maxDepth      = 16
	maxLabelBytes = 128 << 10
)

var (
	fullName      = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*(\.[a-zA-Z_][a-zA-Z0-9_]*)*$`)
	digestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

type Field struct {
	Name     string  `json:"name"`
	Type     string  `json:"type"`
	Path     []int32 `json:"path"`
	Repeated bool    `json:"repeated"`
}

type Description struct {
	Summary
	Fields    []Field `json:"fields"`
	Truncated bool    `json:"truncated"`
}

// Missing flags must not silently turn a repeated field into a scalar or
// an incomplete selector list into a complete one.
type upstreamDescription struct {
	Summary
	Fields []struct {
		Name     string  `json:"name"`
		Type     string  `json:"type"`
		Path     []int32 `json:"path"`
		Repeated *bool   `json:"repeated"`
	} `json:"fields"`
	Truncated *bool `json:"truncated"`
}

func (c *Client) Describe(ctx context.Context, owner, id string) (Description, error) {
	var result upstreamDescription
	if err := c.call(ctx, owner, "describe_definition", map[string]string{"definition_id": id}, &result); err != nil {
		return Description{}, err
	}
	if !result.valid(id) {
		return Description{}, catalog.Fail("workflow_unavailable", nil)
	}
	out := Description{Summary: result.Summary, Fields: make([]Field, len(result.Fields)), Truncated: *result.Truncated}
	for i, field := range result.Fields {
		out.Fields[i] = Field{Name: field.Name, Type: field.Type, Path: field.Path, Repeated: *field.Repeated}
	}
	return out, nil
}

func (d upstreamDescription) valid(id string) bool {
	if d.DefinitionID != id || d.Key == "" || strings.TrimSpace(d.Key) != d.Key || strings.ContainsRune(d.Key, 0) || utf8.RuneCountInString(d.Key) > 128 ||
		len(d.RootMessage) > 1024 || !fullName.MatchString(d.RootMessage) || !digestPattern.MatchString(d.Digest) ||
		d.Truncated == nil || d.Fields == nil || len(d.Fields) > maxFields {
		return false
	}

	remaining := maxLabelBytes
	names := make(map[string]bool, len(d.Fields))
	paths := make(map[[maxDepth]int32]string, len(d.Fields))
	for _, f := range d.Fields {
		remaining -= len(f.Name) + len(f.Type)
		if remaining < 0 || f.Repeated == nil || !fullName.MatchString(f.Name) || !validType(f.Type) || names[f.Name] ||
			len(f.Path) == 0 || len(f.Path) > maxDepth || strings.Count(f.Name, ".")+1 != len(f.Path) {
			return false
		}
		var path [maxDepth]int32
		for i, number := range f.Path {
			if number < 1 || number > 1<<29-1 || (number >= 19000 && number <= 19999) {
				return false
			}
			path[i] = number
		}
		if paths[path] != "" {
			return false
		}
		paths[path] = f.Name
		names[f.Name] = true
	}
	// Every expanded message has a selector of its own. Verify numeric
	// prefixes against the dotted labels independently of response order.
	for path, name := range paths {
		if i := strings.LastIndexByte(name, '.'); i >= 0 {
			path[strings.Count(name, ".")] = 0
			if paths[path] != name[:i] {
				return false
			}
		}
	}
	return true
}

// Workflow emits a scalar name, a qualified message/enum name or map<K,V>.
func validType(name string) bool {
	if strings.HasPrefix(name, "map<") && strings.HasSuffix(name, ">") {
		key, value, ok := strings.Cut(name[4:len(name)-1], ",")
		return ok && fullName.MatchString(key) && fullName.MatchString(value)
	}
	return fullName.MatchString(name)
}
