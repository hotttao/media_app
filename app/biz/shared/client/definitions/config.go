// Package definitions calls the Workflow catalog through Infra or, in
// standalone deployments, an operator-configured MCP endpoint.
package definitions

import (
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"net/url"
	"os"
	"strings"
)

var errConfig = errors.New("invalid workflow MCP configuration")

type Client struct {
	managed  CatalogPost
	endpoint string
	tokens   map[string]string
}

// Load leaves standalone deployments unchanged when no file was selected.
// Once configured, a missing owner mapping must never fall back to local mode.
func Load(path string) (*Client, error) {
	if path == "" {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errConfig
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 1<<20 {
		return nil, errConfig
	}
	var cfg struct {
		URL    string            `json:"url"`
		Tokens map[string]string `json:"tokens"`
	}
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if dec.Decode(&cfg) != nil || dec.Decode(new(any)) != io.EOF || !validEndpoint(cfg.URL) || len(cfg.Tokens) == 0 {
		return nil, errConfig
	}

	seen := make(map[string]bool, len(cfg.Tokens))
	for owner, token := range cfg.Tokens {
		if owner == "" || strings.TrimSpace(owner) != owner || len(owner) > 128 || strings.ContainsAny(owner, "\x00\r\n") ||
			len(token) < 32 || len(token) > 512 || strings.IndexFunc(token, func(r rune) bool { return r < 33 || r > 126 }) >= 0 || seen[token] {
			return nil, errConfig
		}
		seen[token] = true
	}
	return &Client{endpoint: cfg.URL, tokens: cfg.Tokens}, nil
}

func validEndpoint(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return false
	}
	ip, _ := netip.ParseAddr(u.Hostname())
	return u.Scheme == "https" || u.Scheme == "http" && (ip.IsLoopback() || strings.EqualFold(u.Hostname(), "localhost"))
}
