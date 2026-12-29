//go:build ignore

// Run explicitly in media_infra/control_plane to use the platform parser
// without introducing a platform dependency into the media_app module.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"media_infra/control_plane/biz/domain/application"
	"media_infra/control_plane/biz/domain/servicespec"
)

func read(path string) []byte {
	b, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	return b
}

// The publisher appends /mcp to a canonical origin. Reject aliases such as
// explicit default ports that would disguise a shared origin in the samples.
func sampleOrigin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil ||
		(u.Scheme != "http" && u.Scheme != "https") ||
		(u.Scheme == "http" && u.Port() == "80") || (u.Scheme == "https" && u.Port() == "443") {
		log.Fatal("expected a canonical MCP origin")
	}
	origin := u.Scheme + "://" + strings.ToLower(u.Host)
	if raw != origin+"/mcp" {
		log.Fatal("expected a canonical MCP endpoint ending in /mcp")
	}
	return origin
}

func main() {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		log.Fatal("usage: verify <platform sample directory> [workflow service YAML]")
	}
	dir := os.Args[1]
	spec, err := application.Parse(read(filepath.Join(dir, "0002_app.yaml")), true)
	if err != nil {
		log.Fatalf("AppSpec invalid: %#v", err)
	}
	app, workflow := spec.Spec.Servers["media-app"], spec.Spec.Servers["media-workflow"]
	if len(spec.Spec.Servers) != 2 || !app.Identify || workflow.Identify || workflow.URL == "" ||
		len(app.Headers)+len(workflow.Headers) > 0 {
		log.Fatal("only media-app may identify callers, static MCP headers are forbidden")
	}
	var platform struct {
		ClientID string `json:"client_id"`
	}
	if json.Unmarshal(read(filepath.Join(dir, "0003_platform.example.json")), &platform) != nil || platform.ClientID == "" {
		log.Fatal("missing application ID in platform example")
	}
	var private []map[string]string
	want := map[string]string{"client_id": platform.ClientID, "server": "media-app", "url": app.URL}
	if json.Unmarshal(read(filepath.Join(dir, "0001_private_mcp.example.json")), &private) != nil ||
		len(private) != 1 || !maps.Equal(private[0], want) {
		log.Fatal("private MCP example must match the registered app and its AppSpec endpoint")
	}
	if sampleOrigin(app.URL) == sampleOrigin(workflow.URL) {
		log.Fatal("private MCP must have its own origin")
	}
	fmt.Println("private", platform.ClientID, want["server"], app.URL)
	if len(os.Args) == 3 {
		svc, err := servicespec.Parse(read(os.Args[2]))
		if err != nil {
			log.Fatalf("%s: %v", os.Args[2], err)
		}
		if svc.ID != "media-workflow" || workflow.URL != svc.URL {
			log.Fatal("public Workflow ServiceSpec must match the AppSpec binding")
		}
		fmt.Println("catalog", svc.ID, svc.URL)
	}
	available := []application.Resource{{ID: "provider", Name: "main-provider", Kind: "provider", Own: true}}
	for id, agent := range spec.Spec.Agents {
		_, local := agent.MCP["media-app"]
		_, remote := agent.MCP["media-workflow"]
		if !local || remote != (id == "producer" || id == "visual" || id == "editor" || id == "closeup") {
			log.Fatalf("unexpected MCP bindings for %s", id)
		}
		if agent.Prompt == nil || *agent.Prompt != "media-"+id {
			log.Fatalf("missing prompt for %s", id)
		}
		name := *agent.Prompt
		if filepath.Base(name) != name || len(read(filepath.Join(dir, "prompts", name+".md"))) == 0 {
			log.Fatalf("invalid prompt for %s", id)
		}
		available = append(available, application.Resource{ID: name, Name: name, Kind: "prompt", Own: true, Version: 1, Versions: []int{1}})
	}
	resolved, err := spec.Resolve(available)
	if err != nil {
		log.Fatalf("cannot resolve AppSpec: %#v", err)
	}
	if len(resolved.Agents) != 8 || len(spec.Spec.Agents["producer"].Calls) != 7 {
		log.Fatal("expected producer and seven callable roles")
	}
	fmt.Println("offline parse + resolve", len(resolved.Agents), "agents", resolved.Hash())
}
