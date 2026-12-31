//go:build ignore

// Run from media_infra/control_plane so the deployment and the platform
// use the same AppSpec parser. See README.md for the dry run and apply steps.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"media_infra/control_plane/biz/domain/application"
)

type deployment struct {
	Base   string `json:"platform_url"`
	ID     string `json:"client_id"`
	Secret string `json:"client_secret"`
}

func origin(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Hostname() != "" && u.User == nil && u.Path == "" &&
		!strings.ContainsAny(raw, "?#\\ \t\n\r") && (u.Scheme == "https" || u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback())
}

// Match the gateway's canonical origin and explicit private HTTP allowlist.
func mcpOrigin(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || raw != u.Scheme+"://"+strings.ToLower(u.Host) {
		return false
	}
	if u.Scheme == "https" {
		return u.Port() != "443"
	}
	return u.Scheme == "http" && u.Port() != "80" &&
		slices.Contains(strings.Split(os.Getenv("MCP_PROXY_PRIVATE_ORIGINS"), ","), raw)
}

func config(path string) (deployment, error) {
	var d deployment
	f, err := os.Open(path)
	if err != nil {
		return d, errors.New("set CATALOG_PLATFORM_FILE to an absolute path")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() > 1<<20 {
		return d, errors.New("use a private CATALOG_PLATFORM_FILE (0600)")
	}
	dec := json.NewDecoder(f)
	if dec.Decode(&d) != nil || dec.Decode(new(any)) != io.EOF || d.ID == "" || strings.Contains(d.ID, ":") || d.Secret == "" {
		return deployment{}, errors.New("invalid application credentials")
	}
	d.Base = strings.TrimSuffix(d.Base, "/")
	if !origin(d.Base) {
		return deployment{}, errors.New("invalid platform origin")
	}
	return d, nil
}

type release struct {
	spec        []byte
	prompts     map[string][]byte
	workflowURL string
}

func render(dir string, readers, producer bool) (release, error) {
	workflow := readers || producer
	var out release
	app := os.Getenv("MEDIA_APP_ORIGIN")
	remote := os.Getenv("MEDIA_WORKFLOW_ORIGIN")
	provider, model, engine := os.Getenv("MEDIA_PROVIDER"), os.Getenv("MEDIA_MODEL"), os.Getenv("MEDIA_AGENT_TYPE")
	if engine == "" {
		engine = "codex"
	}
	if !mcpOrigin(app) || provider == "" || model == "" {
		return out, errors.New("set MEDIA_APP_ORIGIN, MEDIA_PROVIDER and MEDIA_MODEL; HTTP requires an exact MCP_PROXY_PRIVATE_ORIGINS entry")
	}
	if workflow && (!mcpOrigin(remote) || app == remote) {
		return out, errors.New("set a separate MEDIA_WORKFLOW_ORIGIN matching the registered internal service")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "0002_app.yaml"))
	if err != nil {
		return out, err
	}
	in, err := application.Parse(raw, true)
	if err != nil {
		return out, err
	}
	servers := in.Spec.Servers
	if len(servers) != 2 || !servers["media-app"].Identify || servers["media-workflow"].URL == "" || servers["media-workflow"].Identify ||
		len(servers["media-app"].Headers)+len(servers["media-workflow"].Headers) > 0 {
		return out, errors.New("unexpected MCP credentials or caller policy")
	}
	// Modify the parsed document so operator-supplied values are always JSON
	// strings and fields omitted in YAML remain absent.
	mcp := in.Document["mcp_servers"].(map[string]any)
	mcp["media-app"] = map[string]any{"url": app + "/mcp", "identify_caller": true}
	delete(mcp, "media-workflow")
	if workflow {
		out.workflowURL = remote + "/mcp"
		mcp["media-workflow"] = map[string]any{"url": out.workflowURL}
	}
	out.prompts = map[string][]byte{}
	for name, a := range in.Spec.Agents {
		if a.Prompt == nil || *a.Prompt != "media-"+name {
			return out, fmt.Errorf("invalid prompt name for %s", name)
		}
		text, err := os.ReadFile(filepath.Join(dir, "prompts", *a.Prompt+".md"))
		if err != nil || len(bytes.TrimSpace(text)) == 0 {
			return out, fmt.Errorf("missing prompt for %s", name)
		}
		out.prompts[*a.Prompt], _ = json.Marshal(map[string]string{"content": string(text)})
		agent := in.Document["agents"].(map[string]any)[name].(map[string]any)
		agent["runtime"].(map[string]any)["agent_type"] = engine
		models := agent["model"].(map[string]any)
		models["provider"], models["name"] = provider, model
		if _, ok := a.MCP["media-app"]; !ok {
			return out, fmt.Errorf("missing media-app binding for %s", name)
		}
		if (name == "producer" && !producer) || (name != "producer" && !readers) {
			delete(agent["mcp"].(map[string]any), "media-workflow")
		}
	}
	out.spec, err = json.Marshal(in.Document)
	if err != nil {
		return out, err
	}
	_, err = application.Parse(out.spec, false)
	return out, err
}

// The public catalog requires a user session. Keep the application's Basic
// credentials confined to /apps/v1 and never print the catalog response.
func checkCatalog(client *http.Client, base, id, endpoint string) error {
	token := os.Getenv("USER_TOKEN")
	if token == "" || strings.ContainsAny(token, " \t\r\n") {
		return errors.New("set USER_TOKEN to a platform user token to verify the MCP catalog")
	}
	req, err := http.NewRequest(http.MethodGet, base+"/api/mcp-catalog", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET /api/mcp-catalog: HTTP %d", resp.StatusCode)
	}
	const limit = 4 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return err
	}
	var entries []struct{ ID, URL string }
	if len(body) > limit || json.Unmarshal(body, &entries) != nil {
		return errors.New("invalid MCP catalog response")
	}
	found := false
	for _, entry := range entries {
		if entry.ID != id {
			continue
		}
		if found || entry.URL != endpoint {
			return fmt.Errorf("MCP catalog must contain a unique %s entry at %s", id, endpoint)
		}
		found = true
	}
	if !found {
		return fmt.Errorf("MCP catalog is missing %s", id)
	}
	return nil
}

func (d deployment) publish(r release, apply bool) error {
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if r.workflowURL != "" {
		if err := checkCatalog(client, d.Base, "media-workflow", r.workflowURL); err != nil {
			return err
		}
	}
	send := func(path string, body []byte) error {
		method := "PUT"
		if body == nil {
			method = "GET"
		}
		req, err := http.NewRequest(method, d.Base+"/apps/v1/"+path, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.SetBasicAuth(d.ID, d.Secret)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("%s %s: HTTP %d", method, path, resp.StatusCode)
		}
		var result struct {
			Version int             `json:"version,omitempty"`
			Changed *bool           `json:"changed,omitempty"`
			Plan    json.RawMessage `json:"plan,omitempty"`
			Agents  json.RawMessage `json:"agents,omitempty"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result) != nil {
			return fmt.Errorf("invalid response from %s", path)
		}
		b, _ := json.Marshal(result)
		fmt.Println(path, string(b))
		return nil
	}
	if apply {
		names := make([]string, 0, len(r.prompts))
		for name := range r.prompts {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if err := send("prompts/"+name, r.prompts[name]); err != nil {
				return err
			}
		}
	}
	if err := send("spec?dry_run=true", r.spec); err != nil {
		return err
	}
	if !apply {
		return nil
	}
	if err := send("spec", r.spec); err != nil {
		return err
	}
	return send("spec/status", nil)
}

func main() {
	apply := flag.Bool("apply", false, "publish prompts, preview and apply the complete AppSpec")
	workflow := flag.Bool("workflow-read-only", false, "bind the registered Workflow MCP to selected roles under Infra read-only grants")
	producer := flag.Bool("workflow-producer", false, "bind producer to the registered Workflow MCP (operations require independent Infra approval)")
	flag.Parse()
	if flag.NArg() != 1 {
		log.Fatal("expected the platform sample directory")
	}
	d, err := config(os.Getenv("CATALOG_PLATFORM_FILE"))
	if err != nil {
		log.Fatal(err)
	}
	r, err := render(flag.Arg(0), *workflow, *producer)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("platform %s application %s apply=%t\n%s\n", d.Base, d.ID, *apply, r.spec)
	if err = d.publish(r, *apply); err != nil {
		log.Fatal(err)
	}
}
