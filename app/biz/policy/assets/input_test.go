package assets

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestNameAndProfileLimits(t *testing.T) {
	name := strings.Repeat("茶", 150)
	if got, ok := Name(" " + name + "\t"); !ok || got != name {
		t.Fatalf("trimmed name=%q valid=%v", got, ok)
	}
	for _, bad := range []string{"\t ", name + "茶", "x\x00y"} {
		if _, ok := Name(bad); ok {
			t.Errorf("accepted invalid name %q", bad)
		}
	}
	if _, ok := Profile(nil); ok {
		t.Fatal("accepted null profile")
	}
	p := map[string]any{"x": strings.Repeat("a", MaxProfileBytes-len(`{"x":""}`))}
	if raw, ok := Profile(p); !ok || len(raw) != MaxProfileBytes {
		t.Fatalf("profile at limit: valid=%v bytes=%d", ok, len(raw))
	}
	p["y"] = 1
	if _, ok := Profile(p); ok {
		t.Fatal("accepted oversized profile")
	}
}

func TestScopeIDsAndPaging(t *testing.T) {
	id := "dbbe43a7-cba3-4486-b296-63103b8db2a4"
	ids, ok := ScopeIDs([]string{id, strings.ToUpper(id), id})
	if !ok || len(ids) != 1 || ids[0] != id {
		t.Fatalf("scope IDs=%v valid=%v", ids, ok)
	}
	for _, bad := range [][]string{nil, {id, ""}, {uuid.Nil.String()}, {strings.ReplaceAll(id, "-", "")}} {
		if _, ok := ScopeIDs(bad); ok {
			t.Errorf("accepted invalid scope IDs %v", bad)
		}
	}
	if after, limit, ok := Pagination("", nil); !ok || after != uuid.Nil || limit != 20 {
		t.Fatalf("unexpected default %v %d %v", after, limit, ok)
	}
	if after, limit, ok := Pagination(id, new(50)); !ok || after.String() != id || limit != 50 {
		t.Fatalf("unexpected valid page %v %d %v", after, limit, ok)
	}
	for _, bad := range []int{-1, 0, 51} {
		if _, _, ok := Pagination(id, &bad); ok {
			t.Errorf("accepted limit %d", bad)
		}
	}
	if _, _, ok := Pagination("abc", nil); ok {
		t.Fatal("accepted bad cursor")
	}
}
