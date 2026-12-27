package definitions

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestValidateDescription(t *testing.T) {
	const field = `{"name":"tags","type":"string","path":[1],"repeated":false}`
	const child = `{"name":"tags.label","type":"string","path":[2,3],"repeated":false}`
	const mapField = `{"name":"info","type":"map<string,media.Info>","path":[536870911],"repeated":false}`
	base := `{"definition_id":"` + definitionID + `","key":"产品","root_message":"media.Product","digest":"` + strings.Repeat("a", 64) + `","truncated":false,"fields":[` + field + `]}`
	check := func(t *testing.T, raw string, want bool) {
		t.Helper()
		var result upstreamDescription
		if err := json.Unmarshal([]byte(raw), &result); err != nil {
			t.Fatal(err)
		}
		if result.valid(definitionID) != want {
			t.Fatalf("expected valid=%v", want)
		}
	}
	check(t, base, true)
	check(t, strings.Replace(base, field, "", 1), true)
	check(t, strings.Replace(base, field, mapField, 1), true)
	deepName := strings.Repeat("a.", 16) + "name"
	deepPath := strings.Repeat("1,", 16) + "1"
	for _, tc := range []struct{ name, from, to string }{
		{"mismatched id", definitionID, "94ce596f-33a2-43af-94b4-46515563d671"},
		{"missing key", "产品", ""},
		{"invalid root", "media.Product", "media..Product"},
		{"invalid digest", strings.Repeat("a", 64), "private"},
		{"missing truncated", `"truncated":false,`, ""},
		{"missing repeated", `,"repeated":false`, ""},
		{"null repeated", `"repeated":false`, `"repeated":null`},
		{"null fields", "[" + field + "]", "null"},
		{"missing fields", `,"fields":[` + field + "]", ""},
		{"null selector", field, "null"},
		{"null path", "[1]", "null"},
		{"empty path", "[1]", "[]"},
		{"zero", "[1]", "[0]"},
		{"negative", "[1]", "[-1]"},
		{"reserved", "[1]", "[19000]"},
		{"overflow", "[1]", "[536870912]"},
		{"depth", field, fmt.Sprintf(`{"name":"%s","type":"string","path":[%s],"repeated":false}`, deepName, deepPath)},
		{"duplicate name", field, field + "," + strings.Replace(field, "[1]", "[2]", 1)},
		{"duplicate path", field, field + "," + strings.Replace(field, "tags", "tag", 1)},
		{"wrong parent", field, field + "," + child},
		{"wrong label depth", "tags", "tags.label"},
		{"missing name", "tags", ""},
		{"missing type", "string", ""},
		{"label size", "tags", strings.Repeat("a", maxLabelBytes)},
	} {
		t.Run(tc.name, func(t *testing.T) { check(t, strings.Replace(base, tc.from, tc.to, 1), false) })
	}
	var fields []string
	for i := 1; i <= maxFields+1; i++ {
		fields = append(fields, fmt.Sprintf(`{"name":"f%d","type":"string","path":[%d],"repeated":false}`, i, i))
	}
	check(t, strings.Replace(base, field, strings.Join(fields[:maxFields], ","), 1), true)
	check(t, strings.Replace(base, field, strings.Join(fields, ","), 1), false)
}
