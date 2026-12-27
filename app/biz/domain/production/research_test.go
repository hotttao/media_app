package production

import (
	"reflect"
	"testing"
)

func TestObservationEvidence(t *testing.T) {
	samples := []Sample{
		{ID: "one", Likes: 1, Signals: map[string]string{"opening": " 开罐 ", "background": "公园"}},
		{ID: "two", Likes: 2, Signals: map[string]string{"opening": "问候", "clothing": "衬衫"}},
		{ID: "three", Signals: map[string]string{"opening": "开罐"}},
	}
	want := []Finding{{"background", "公园", []string{"one"}}, {"clothing", "衬衫", []string{"two"}}, {"opening", "开罐", []string{"one", "three"}}}
	if got := Findings(samples); !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	samples[1].Likes++
	if got := Findings(samples)[2]; got.Value != "问候" || len(got.Evidence) != 1 || got.Evidence[0] != "two" {
		t.Fatal(got)
	}
}

func TestSampleValidation(t *testing.T) {
	s := Sample{ID: "1", URL: "https://example.org/video", Signals: map[string]string{"background": "海边"}}
	if !ValidSample(s) {
		t.Fatal("rejected valid sample")
	}
	for _, u := range []string{"https://user:password@example.org", "https://example.org/?token=abc", "http://example.org", "https://example.org/#id"} {
		if ValidSource(u) {
			t.Fatal(u)
		}
	}
	s.Signals["identity"] = "unverified"
	if ValidSample(s) {
		t.Fatal("accepted unsupported field")
	}
}
