package definitions

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestManagedCatalogBounds(t *testing.T) {
	for _, tc := range []struct {
		tool    string
		limit   int64
		timeout time.Duration
		write   bool
	}{
		{"get_resource", 12 << 20, 8 * time.Second, false},
		{"get_definition", 4 << 20, 8 * time.Second, false},
		{"import_resource", 4 << 20, 8 * time.Second, true},
		{"assemble_clip", 4 << 20, 20 * time.Second, true},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			c := Managed(func(ctx context.Context, owner string, write bool, body []byte, max int64) ([]byte, error) {
				end, ok := ctx.Deadline()
				if !ok || time.Until(end) > tc.timeout || time.Until(end) < tc.timeout-time.Second || max != tc.limit || owner != "local" || write != tc.write {
					t.Error("lost bounds or effective user")
				}
				var item map[string]json.RawMessage
				if json.Unmarshal(body, &item) != nil || len(item) != 2 || item["name"] == nil || item["input"] == nil {
					t.Error("expected exactly name and input")
				}
				return []byte(`{"data":{"value":9007199254740993}}`), nil
			})
			var out struct{ Value int64 }
			if err := c.Call(t.Context(), "local", tc.tool, map[string]string{}, "", &out); err != nil || out.Value != 9007199254740993 {
				t.Errorf("lost integer precision: %v", err)
			}
		})
	}
	c := Managed(func(context.Context, string, bool, []byte, int64) ([]byte, error) {
		t.Fatal("oversized request reached the platform")
		return nil, nil
	})
	checkCode(t, c.Call(t.Context(), "local", "import_resource", map[string]string{"content_base64": strings.Repeat("x", 2<<20)}, "key", &struct{}{}), "invalid_input")
}
