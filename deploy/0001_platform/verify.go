//go:build ignore

// Run explicitly in media_infra/control_plane to use the platform parser
// without introducing a platform dependency into the media_app module.
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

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
	services := map[string]string{"media-app": filepath.Join(dir, "0001_service.yaml")}
	if len(os.Args) == 3 {
		services["media-workflow"] = os.Args[2]
	}
	for id, path := range services {
		svc, err := servicespec.Parse(read(path))
		if err != nil {
			log.Fatalf("%s: %v", path, err)
		}
		if id != svc.ID || spec.Spec.Servers[id].URL != svc.URL {
			log.Fatalf("unmatched MCP URL for %s", svc.ID)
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
