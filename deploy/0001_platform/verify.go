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
	if len(os.Args) != 2 {
		log.Fatal("usage: verify <platform sample directory>")
	}
	dir := os.Args[1]
	spec, err := application.Parse(read(filepath.Join(dir, "0002_app.yaml")), true)
	if err != nil {
		log.Fatalf("AppSpec invalid: %#v", err)
	}
	for _, path := range []string{"0001_service.yaml", "../../../media_workflow/deploy/0001_platform/0001_service.yaml"} {
		svc, err := servicespec.Parse(read(filepath.Join(dir, path)))
		if err != nil {
			log.Fatalf("%s: %v", path, err)
		}
		if spec.Spec.Servers[svc.ID].URL != svc.URL {
			log.Fatalf("unmatched MCP URL for %s", svc.ID)
		}
		fmt.Println("catalog", svc.ID, svc.URL)
	}
	available := []application.Resource{{ID: "provider", Name: "main-provider", Kind: "provider", Own: true}}
	for id, agent := range spec.Spec.Agents {
		if agent.Prompt == nil {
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
