package assets

import (
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

const MaxProfileBytes = 64 << 10

func ID(raw string) (uuid.UUID, bool) {
	// uuid.Parse also accepts URNs, braces and unhyphenated hex.
	id, err := uuid.Parse(raw)
	return id, len(raw) == 36 && err == nil && id != uuid.Nil
}

func Name(raw string) (string, bool) {
	name := strings.TrimSpace(raw)
	return name, name != "" && utf8.RuneCountInString(name) <= 150 && !strings.ContainsRune(name, 0)
}

func Profile(profile map[string]any) (json.RawMessage, bool) {
	if profile == nil {
		return nil, false
	}
	raw, err := json.Marshal(profile)
	return raw, err == nil && len(raw) <= MaxProfileBytes
}

// ScopeIDs normalizes IDs before deduplicating. Mixed case spellings of the
// same UUID must not inflate the count used in the ownership check.
func ScopeIDs(raw []string) ([]string, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	seen := make(map[uuid.UUID]bool, len(raw))
	ids := make([]string, 0, len(raw))
	for _, value := range raw {
		id, ok := ID(value)
		if !ok {
			return nil, false
		}
		if !seen[id] {
			ids = append(ids, id.String())
			seen[id] = true
		}
	}
	return ids, true
}

func Pagination(after string, limit *int) (uuid.UUID, int, bool) {
	size := 20
	if limit != nil {
		size = *limit
	}
	if size < 1 || size > 50 {
		return uuid.Nil, 0, false
	}
	if after == "" {
		return uuid.Nil, size, true
	}
	cursor, ok := ID(after)
	return cursor, size, ok
}
