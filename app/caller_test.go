package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"media_app/app/biz/handler/assets"
	"media_app/app/biz/handler/catalogmcp"
	"media_app/app/biz/handler/production"
	"media_app/app/biz/shared/catalog"
	w "media_app/app/biz/workflow/production"
	nap "media_infra/pkg/server-sdk"
)

type captureCall struct{ owner, name, key string }

func (c *captureCall) Run(_ context.Context, tool catalog.Tool, owner, key string, _ json.RawMessage) (json.RawMessage, error) {
	c.owner, c.name, c.key = owner, tool.Name, key
	return json.RawMessage(`{"ok":true}`), nil
}

func TestManagedAgentBoundaries(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	enc := base64.RawURLEncoding.EncodeToString
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kid": "local", "crv": "P-256", "kty": "EC", "x": enc(key.X.FillBytes(make([]byte, 32))), "y": enc(key.Y.FillBytes(make([]byte, 32))),
		}}})
	}))
	defer server.Close()
	token := func(ext string) string {
		now := time.Now().Unix()
		payload, _ := json.Marshal(map[string]any{"aud": "media", "sub": "platform-user", "workspace_id": "ws", "ext": ext, "iat": now, "exp": now + 300})
		message := enc([]byte(`{"alg":"ES256","kid":"local"}`)) + "." + enc(payload)
		hash := sha256.Sum256([]byte(message))
		r, s, err := ecdsa.Sign(rand.Reader, key, hash[:])
		if err != nil {
			t.Fatal(err)
		}
		sig := make([]byte, 64)
		r.FillBytes(sig[:32])
		s.FillBytes(sig[32:])
		return message + "." + enc(sig)
	}
	verifier, err := nap.NewCallerVerifier(server.URL, "media")
	if err != nil {
		t.Fatal(err)
	}
	direct := strings.Repeat("test", 10)
	path := filepath.Join(t.TempDir(), "credentials.json")
	data, err := json.Marshal([]map[string]any{{"token": direct, "owner": "independent", "read_only": false}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	credentials, err := catalogmcp.LoadCredentials(path)
	if err != nil {
		t.Fatal(err)
	}
	tools := append(assets.Tools(nil), production.Tools(&w.Service{}, nil)...)
	exec := new(captureCall)
	h, err := catalogmcp.NewWithPlatform("media", credentials, exec, tools, verifier, map[string]catalogmcp.PlatformOwner{
		"a": {Owner: "studio"}, "b": {Owner: "observer", ReadOnly: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	const list = `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`
	call := func(name, input string) string {
		return fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":{"items":[{"request_key":"retry","input":%s}]}}}`, name, input)
	}
	run := func(want int, body string, statements ...string) string {
		t.Helper()
		*exec = captureCall{}
		r := httptest.NewRequest("POST", "http://localhost/mcp", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		r.Header.Set("Authorization", "Bearer "+direct)
		r.Header.Set("X-Workspace-Id", "another-workspace")
		r.Header.Set("X-Agent-Id", "admin")
		for _, s := range statements {
			r.Header.Add(nap.CallerHeader, s)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != want {
			t.Fatalf("status %d, expected %d: %s", rec.Code, want, rec.Body.String())
		}
		return rec.Body.String()
	}
	a, b := token("a"), token("b")
	for _, s := range []string{"", "fake", token(""), token("unknown"), a + "bad"} {
		run(401, list, s)
	}
	run(401, list, a, b)
	full := run(200, list)
	writer := run(200, list, a)
	reader := run(200, list, b)
	if !strings.Contains(full, "review_production") || !strings.Contains(writer, "plan_production") || strings.Contains(reader, "plan_production") || !strings.Contains(reader, "list_assets") {
		t.Fatalf("unexpected tool discovery: %s", writer)
	}
	for _, name := range []string{"review_production", "review_research", "save_asset", "detach_asset_scope", "register_asset_definition"} {
		if strings.Contains(writer, name) || !strings.Contains(run(200, call(name, `{}`), a), "-32602") || exec.owner != "" {
			t.Errorf("agent granted %s", name)
		}
	}
	draft := call("plan_production", `{"name":"demo","brief":"test","shots":[{"asset_id":"a"}]}`)
	if !strings.Contains(run(200, draft, b), "-32602") || exec.owner != "" {
		t.Fatal("reader obtained write access")
	}
	if reply := run(200, draft, a); *exec != (captureCall{"studio", "plan_production", "retry"}) {
		t.Fatalf("draft not delegated: %+v %s", exec, reply)
	}
	for statement, owner := range map[string]string{a: "studio", b: "observer"} {
		if reply := run(200, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_assets","arguments":{"items":[{"input":{}}]}}}`, statement); exec.owner != owner {
			t.Fatalf("wrong principal: %+v %s", exec, reply)
		}
	}
	h, err = catalogmcp.New("standalone", credentials, exec, tools)
	if err != nil {
		t.Fatal(err)
	}
	run(401, list, a)
	run(200, list)
}
