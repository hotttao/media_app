package production

import (
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

var Fields = []string{"personality", "background", "clothing", "opening", "categories"}

func ValidSource(raw string) bool {
	u, err := url.Parse(raw)
	return len(raw) <= 1200 && err == nil && u.User == nil && u.Hostname() != "" && u.Scheme == "https" && u.RawQuery == "" && u.Fragment == ""
}

func ValidSample(s Sample) bool {
	if !ValidSource(s.URL) || strings.TrimSpace(s.ID) == "" || len(s.ID) > 128 || s.Likes < 0 || s.Likes > 1e10 || len(s.Signals) == 0 {
		return false
	}
	for key, v := range s.Signals {
		if !slices.Contains(Fields, key) || strings.TrimSpace(v) == "" || utf8.RuneCountInString(v) > 200 {
			return false
		}
	}
	return true
}

// Rank the supplied observations, never infer unobserved attributes. Each proposed
// field cites only videos reporting that value. Ties are resolved by first observation.
func Findings(samples []Sample) []Finding {
	var out []Finding
	for _, field := range Fields {
		scores := map[string]int64{}
		evidence := map[string][]string{}
		var winner string
		for _, s := range samples {
			value := strings.TrimSpace(s.Signals[field])
			if value == "" {
				continue
			}
			scores[value] += int64(s.Likes) + 1
			evidence[value] = append(evidence[value], s.ID)
		}
		for _, s := range samples {
			v := strings.TrimSpace(s.Signals[field])
			if scores[v] > scores[winner] {
				winner = v
			}
		}
		if winner != "" {
			out = append(out, Finding{field, winner, evidence[winner]})
		}
	}
	return out
}
