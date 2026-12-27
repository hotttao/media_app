package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServerOnlyConfig(t *testing.T) {
	disabled, err := Load("")
	if err != nil || disabled != nil {
		t.Fatal("empty should disable Agent")
	}
	if mode, _ := disabled.Access("trial"); mode != "disabled" {
		t.Fatal(mode)
	}
	const user = `{"owner":"trial","external_id":"one","display_name":"青柠","read_only":false}`
	const valid = `{"platform_url":"https://platform.example","client_id":"app","client_secret":"secret","users":[` + user + `]}`
	path := filepath.Join(t.TempDir(), "platform.json")
	load := func(body string) (*Connection, error) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return Load(path)
	}
	cfg, err := load(valid)
	if err != nil {
		t.Fatal(err)
	}
	if mode, ro := cfg.Access("trial"); mode != "platform" || ro {
		t.Fatal(mode, ro)
	}
	if mode, _ := cfg.Access("one"); mode != "disabled" {
		t.Fatal("external ID isn't an owner")
	}
	if cfg.Verifier == nil || len(cfg.Users()) != 1 {
		t.Fatal("incomplete setup")
	}
	for _, body := range []string{
		valid + "{}", strings.Replace(valid, "https://", "http://", 1),
		strings.Replace(valid, "platform.example", "platform.example/a", 1),
		strings.Replace(valid, "one", "bad space", 1),
		strings.Replace(valid, "one", strings.Repeat("x", 129), 1),
		strings.Replace(valid, `,"read_only":false`, "", 1),
		strings.Replace(valid, "users", "unknown", 1),
		strings.Replace(valid, user, fmt.Sprintf("%s,%s", user, strings.Replace(user, "trial", "other", 1)), 1),
		strings.Replace(valid, user, fmt.Sprintf("%s,%s", user, strings.Replace(user, "one", "two", 1)), 1),
		strings.Replace(valid, user, "", 1),
	} {
		if _, err := load(body); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("expected redacted configuration error")
		}
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := load(valid); err == nil {
		t.Fatal("readable credential file accepted")
	}
}
