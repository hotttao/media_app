package catalogmcp

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"

	"media_app/app/biz/shared/client/platform"
)

const workflowID = "bbd2e9e8-e617-4370-ba30-619070475c32"
const draftRoute = "/api/app/workflows"
const serviceRoute = "/api/app/service-panels/media-workflow"
const fixtureScript = "window.tos.registerPanel({})"

// The legacy app wires its session-bound handlers on a Hertz instance.
// Check both sets of protocol annotations against that actual registration.
func TestPanelRoutesMatchIDL(t *testing.T) {
	h, _ := testWeb(t, true)
	routes := map[string]bool{}
	for _, r := range h.Routes() {
		if strings.HasPrefix(r.Path, "/api/app/workflow") || strings.HasPrefix(r.Path, panelPath) || strings.HasPrefix(r.Path, imagesPath) {
			routes[r.Method+" "+r.Path] = true
		}
	}
	proto, err := os.ReadFile("../../../../idl/app/service_panel.proto")
	if err != nil {
		t.Fatal(err)
	}
	paths := regexp.MustCompile(`option \(api\.(\w+)\) = "([^"]+)"`).FindAllStringSubmatch(string(proto), -1)
	if len(paths) == 0 || len(paths) != len(routes) {
		t.Fatalf("protocol has %d paths, router has %d", len(paths), len(routes))
	}
	param := regexp.MustCompile(`:(\w+)`)
	for _, path := range paths {
		method, url := path[1], path[2]
		key := strings.ToUpper(method) + " " + url
		pattern := fmt.Sprintf(`option (google.api.http) = {%s: "%s"`, method, param.ReplaceAllString(url, "{$1}"))
		if !routes[key] || !strings.Contains(string(proto), pattern) {
			t.Errorf("missing or duplicated route %s", key)
		}
		delete(routes, key)
	}
}

func fixtureHash() string { return fmt.Sprintf("%x", sha256.Sum256([]byte(fixtureScript))) }

func panelCookie(t *testing.T, h *server.Hertz, token string) ut.Header {
	t.Helper()
	login := requestWeb(t, h, 200, "POST", "/api/session", `{"token":"`+token+`"}`, jsonType, origin)
	cookie, err := http.ParseSetCookie(string(login.Header().Peek("Set-Cookie")))
	if err != nil {
		t.Fatal(err)
	}
	return ut.Header{Key: "Cookie", Value: cookie.Name + "=" + cookie.Value}
}

func writeApproval(t *testing.T, actions ...string) {
	t.Helper()
	permissions, _ := json.Marshal(actions)
	cfg := fmt.Sprintf(`[{"service":"media-workflow","panel":"media-workflow","plugin":"media-workflow-web","hostApi":"nap.panel/v1","artifacts":[{"version":"v1","sha256":%q}],"actions":%s}]`, fixtureHash(), permissions)
	if err := os.WriteFile(os.Getenv("PANEL_TRUST_FILE"), []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
}

func panelServer(t *testing.T, upstream http.HandlerFunc) *server.Hertz {
	t.Helper()
	dist := t.TempDir()
	t.Setenv("PANEL_TRUST_FILE", filepath.Join(dist, "trust.json"))
	writeApproval(t, "draft.get", "draft.list", "draft.create", "draft.save", "dangerous.run")
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Cookie") != "" || r.Header.Get("X-Forwarded-Host") != "" || r.Header.Get("X-Owner") != "" {
			t.Error("forwarded browser headers")
		}
		if user, ok := strings.CutPrefix(r.URL.Path, "/apps/v1/users/"); ok {
			id, action, _ := strings.Cut(user, "/")
			if id != "u1" && id != "u2" && id != "u3" {
				t.Error("unexpected external id")
			}
			switch r.Method + " " + action {
			case "PUT ":
				fmt.Fprintf(w, `{"external_id":%q}`, id)
			case "POST token":
				fmt.Fprintf(w, `{"access_token":"managed-bearer-%s","token_type":"Bearer","expires_in":3600}`, id)
			default:
				t.Error("panel or workflow created a workspace")
			}
			return
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer managed-bearer-") {
			t.Error("wrong authentication")
		}
		upstream(w, r)
	}))
	t.Cleanup(s.Close)
	file := filepath.Join(dist, "platform.json")
	cfg := fmt.Sprintf(`{"platform_url":%q,"client_id":"app-id","client_secret":"test-secret","users":[
    {"owner":"alpha","external_id":"u1","display_name":"Alpha","read_only":false},
    {"owner":"beta","external_id":"u2","display_name":"Beta","read_only":false},
    {"owner":"gamma","external_id":"u3","display_name":"Gamma","read_only":true}]}`, s.URL)
	if err := os.WriteFile(file, []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	conn, err := platform.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	creds := auth{
		sha256.Sum256([]byte(editorToken)):     {principal: principal{owner: "alpha"}},
		sha256.Sum256([]byte(viewerToken)):     {principal: principal{owner: "beta", readOnly: true}},
		sha256.Sum256([]byte(restrictedToken)): {principal: principal{owner: "gamma"}},
	}
	h := server.New()
	if err := RegisterApplication(h, dist, creds, new(webExecutor), nil, conn); err != nil {
		t.Fatal(err)
	}
	return h
}

const restrictedToken = "restricted-user-token-for-panel-fixtures"

func TestProductPanelUsesManagedUser(t *testing.T) {
	var calls atomic.Int32
	h := panelServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch r.Method + " " + r.URL.RequestURI() {
		case "GET /api/mcp-catalog":
			io.WriteString(w, `[{"id":"media-workflow","ui_panel":"media-workflow","url":"http://private"}]`)
		case "GET /api/plugins":
			io.WriteString(w, `[{"id":"media-workflow-web","version":"v1","owns":{"panels":[{"id":"media-workflow"}]},"bundleUrl":"https://wrong"}]`)
		case "GET /api/plugins/media-workflow-web/bundle.js?v=v1":
			w.Header().Set("Cache-Control", "public,immutable")
			w.Header().Set("ETag", `"media-workflow-web-v1"`)
			w.Header().Set("Content-Type", "application/javascript")
			io.WriteString(w, fixtureScript)
		default:
			t.Errorf("unexpected %s", r.URL)
		}
	})
	editorSession := panelCookie(t, h, editorToken)
	requestWeb(t, h, 401, "GET", serviceRoute, "", editor)
	requestWeb(t, h, 401, "GET", serviceRoute, "", editorSession, editor)
	requestWeb(t, h, 403, "GET", serviceRoute, "", editorSession, ut.Header{Key: "Origin", Value: "http://other.invalid"})
	requestWeb(t, h, 404, "GET", "/api/app/service-panels/unknown", "", editorSession)
	path := serviceRoute + "/bundle.js?sha256=" + fixtureHash()
	requestWeb(t, h, 403, "GET", path, "", editorSession, ut.Header{Key: "Sec-Fetch-Site", Value: "same-site"})
	for _, invalid := range []string{serviceRoute + "?plugin=x", path + "&sha256=" + fixtureHash(), path + "&url=x", serviceRoute + "/bundle.js", serviceRoute + "/bundle.js?sha256=bad"} {
		requestWeb(t, h, 400, "GET", invalid, "", editorSession)
	}
	if calls.Load() != 0 {
		t.Fatal("invalid requests reached platform")
	}
	info := requestWeb(t, h, 200, "GET", serviceRoute, "", editorSession, ut.Header{Key: "X-Owner", Value: "beta"})
	if !strings.Contains(info.Body.String(), path) || !strings.Contains(info.Body.String(), "draft.create") || strings.Contains(info.Body.String(), "dangerous") || strings.Contains(info.Body.String(), "http") || strings.Contains(info.Body.String(), "bearer") {
		t.Fatal(info.Body.String())
	}
	js := requestWeb(t, h, 200, "GET", path, "", editorSession)
	if js.Body.String() != fixtureScript || calls.Load() != 5 {
		t.Fatal("script corruption or no revalidation")
	}
	for _, res := range []*ut.ResponseRecorder{info, js} {
		if string(res.Header().Peek("Cache-Control")) != "private, no-store" || string(res.Header().Peek("X-Content-Type-Options")) != "nosniff" || string(res.Header().Peek("Cross-Origin-Resource-Policy")) != "same-origin" {
			t.Error("unsafe headers")
		}
	}
	for _, token := range []string{viewerToken, restrictedToken} {
		session := panelCookie(t, h, token)
		data := requestWeb(t, h, 200, "GET", serviceRoute, "", session).Body.String()
		if !strings.Contains(data, "draft.get") || strings.Contains(data, "draft.create") || strings.Contains(data, "draft.save") {
			t.Errorf("reader manifest %s", data)
		}
		requestWeb(t, h, 403, "POST", draftRoute, createJSON, session, jsonType, origin)
		requestWeb(t, h, 403, "PUT", draftRoute+"/"+workflowID, saveJSON, session, jsonType, origin)
	}
	requestWeb(t, h, 409, "GET", serviceRoute+"/bundle.js?sha256="+strings.Repeat("a", 64), "", editorSession)
	t.Setenv("PANEL_TRUST_FILE", "")
	requestWeb(t, h, 503, "GET", serviceRoute, "", editorSession)
	requestWeb(t, h, 503, "GET", draftRoute, "", editorSession)
}

const createJSON = `{"name":"first","nodes":[{"key":"draft","inputs":[]}],"request_key":"intent-a"}`
const saveJSON = `{"name":"next","nodes":[],"request_key":"intent-b","expected_revision":1}`

func TestProductWorkflowBoundaries(t *testing.T) {
	var calls atomic.Int32
	h := panelServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.RequestURI() != "/_saas/media-workflow/catalog" {
			t.Errorf("unexpected %v", r.URL)
		}
		calls.Add(1)
		var row struct {
			Name  string         `json:"name"`
			Key   string         `json:"request_key"`
			Input map[string]any `json:"input"`
		}
		if json.NewDecoder(r.Body).Decode(&row) != nil {
			t.Error("invalid body")
		}
		if r.Header.Get("Authorization") != "Bearer managed-bearer-u1" {
			io.WriteString(w, `{"code":"not_found","details":"private failure"}`)
			return
		}
		switch row.Name {
		case "create_workflow_draft":
			if row.Key != "intent-a" || len(row.Input) != 2 || row.Input["name"] != "first" {
				t.Errorf("wrong create %+v", row)
			}
			fmt.Fprintf(w, `{"data":{"workflow_id":%q,"name":"first","revision":1,"ref":{"kind":"workflow.draft","id":%q,"revision":1}}}`, workflowID, workflowID)
		case "save_workflow_draft":
			if row.Input["workflow_id"] != workflowID || len(row.Input) != 4 || row.Input["expected_revision"] != float64(1) {
				t.Errorf("wrong update %+v", row)
			}
			if row.Key != "intent-b" {
				io.WriteString(w, `{"code":"revision_conflict"}`)
				return
			}
			fmt.Fprintf(w, `{"data":{"workflow_id":%q,"name":"next","revision":2,"nodes":[]}}`, workflowID)
		case "get_workflow_draft":
			if row.Input["workflow_id"] != workflowID || len(row.Input) != 1 {
				t.Errorf("wrong id %+v", row)
			}
			fmt.Fprintf(w, `{"data":{"workflow_id":%q,"name":"first","revision":1,"nodes":[],"owner":"secret","actions":["dangerous.run"]}}`, workflowID)
		case "list_workflow_drafts":
			if len(row.Input) != 2 || row.Input["after"] != workflowID || row.Input["limit"] != float64(10) {
				t.Errorf("wrong list %+v", row)
			}
			io.WriteString(w, `{"data":{"items":[]}}`)
		default:
			t.Errorf("unexpected tool %s", row.Name)
		}
	})
	cookie := panelCookie(t, h, editorToken)
	idRoute := draftRoute + "/" + workflowID
	requestWeb(t, h, 401, "GET", draftRoute, "", editor)
	requestWeb(t, h, 403, "POST", draftRoute, createJSON, jsonType, cookie)
	requestWeb(t, h, 403, "PUT", idRoute, saveJSON, cookie, jsonType, ut.Header{Key: "Origin", Value: "http://wrong"})
	for _, bad := range []string{"?owner=alpha", "?limit=1&limit=1", "?limit=101", "?after=bad", "?name=publish_workflow", "?workspace_id=ws"} {
		requestWeb(t, h, 400, "GET", draftRoute+bad, "", cookie)
	}
	requestWeb(t, h, 400, "GET", draftRoute+"/not-a-uuid", "", cookie)
	requestWeb(t, h, 400, "GET", draftRoute+"/00000000-0000-0000-0000-000000000000", "", cookie)
	requestWeb(t, h, 400, "PUT", idRoute, createJSON, cookie, origin, jsonType)
	requestWeb(t, h, 400, "PUT", idRoute+"?owner=x", saveJSON, cookie, origin, jsonType)
	for _, extra := range []string{`"owner":"x"`, `"name":"override"`, `"workflow_id":null`, `"expected_revision":0`, `"expected_revision":null`, `"workspace_id":"another"`, `"nodes":[]`, `"request_key":"k"`} {
		requestWeb(t, h, 400, "POST", draftRoute, "{"+extra+","+createJSON[1:], cookie, jsonType, origin)
	}
	if calls.Load() != 0 {
		t.Fatal("unexpected platform call")
	}
	requestWeb(t, h, 200, "GET", draftRoute+"?limit=10&after="+workflowID, "", cookie)
	requestWeb(t, h, 200, "POST", draftRoute, createJSON, cookie, origin, jsonType)
	detail := requestWeb(t, h, 200, "GET", idRoute, "", cookie).Body.String()
	if !strings.Contains(detail, "draft.save") || strings.Contains(detail, "dangerous") || strings.Contains(detail, "secret") {
		t.Error(detail)
	}
	requestWeb(t, h, 200, "PUT", idRoute, saveJSON, cookie, origin, jsonType)
	conflict := requestWeb(t, h, 409, "PUT", idRoute, strings.ReplaceAll(saveJSON, "intent-b", "intent-c"), cookie, origin, jsonType)
	if !strings.Contains(conflict.Body.String(), "revision_conflict") {
		t.Error(conflict.Body.String())
	}
	other := panelCookie(t, h, viewerToken)
	missing := requestWeb(t, h, 404, "GET", idRoute, "", other)
	if strings.Contains(missing.Body.String(), "private") {
		t.Error("leaked upstream message")
	}
	writeApproval(t, "draft.get")
	requestWeb(t, h, 403, "POST", draftRoute, createJSON, cookie, origin, jsonType)
	requestWeb(t, h, 403, "PUT", idRoute, saveJSON, cookie, origin, jsonType)
	requestWeb(t, h, 200, "GET", idRoute, "", cookie)
	if calls.Load() != 7 {
		t.Errorf("unexpected calls %d", calls.Load())
	}
}

func TestProductWorkflowNoStandaloneFallback(t *testing.T) {
	h, e := testWeb(t, true)
	session := panelCookie(t, h, editorToken)
	requestWeb(t, h, 503, "GET", serviceRoute, "", session)
	requestWeb(t, h, 503, "GET", draftRoute, "", session)
	requestWeb(t, h, 503, "POST", draftRoute, createJSON, session, origin, jsonType)
	if e.calls != 0 {
		t.Fatal("accessed standalone catalog")
	}
}
