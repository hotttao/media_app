// Package platform binds a Media App account to its managed agents.
// Only the application backend sees the platform's credentials.
package platform

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strings"

	nap "media_infra/pkg/server-sdk"
)

type User struct {
	Owner       string `json:"owner"`
	ExternalID  string `json:"external_id"`
	DisplayName string `json:"display_name"`
	ReadOnly    bool   `json:"read_only"`
}

type Connection struct {
	client   *nap.Client
	Verifier *nap.CallerVerifier
	byOwner  map[string]User
	mode     string
}

var validExternal = regexp.MustCompile(`^[A-Za-z0-9._@+-]{1,128}$`)

var badConfig = errors.New("invalid CATALOG_PLATFORM_FILE: check permissions, origin, credentials and unique user mappings")

func Load(file string) (*Connection, error) {
	if file == "" {
		return nil, nil
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, badConfig
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() > 1<<20 {
		return nil, badConfig
	}
	var cfg struct {
		URL      string `json:"platform_url"`
		ClientID string `json:"client_id"`
		Secret   string `json:"client_secret"`
		Mode     string `json:"mode"`
		Users    []struct {
			Owner       string `json:"owner"`
			ExternalID  string `json:"external_id"`
			DisplayName string `json:"display_name"`
			ReadOnly    *bool  `json:"read_only"`
		} `json:"users"`
	}
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if dec.Decode(&cfg) != nil || dec.Decode(new(any)) != io.EOF || len(cfg.Users) == 0 {
		return nil, badConfig
	}
	if cfg.Mode == "" {
		cfg.Mode = "platform"
	}
	if cfg.Mode != "platform" && cfg.Mode != "trial" {
		return nil, badConfig
	}
	u, err := url.Parse(cfg.URL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Path != "" && u.Path != "/" {
		return nil, badConfig
	}
	ip, _ := netip.ParseAddr(u.Hostname())
	local := ip.IsLoopback()
	if (u.Scheme != "https" && !(u.Scheme == "http" && local)) || (cfg.Mode == "trial" && !local) {
		return nil, badConfig
	}
	base := strings.TrimRight(cfg.URL, "/")
	client, err := nap.New(nap.Config{BaseURL: base, ClientID: cfg.ClientID, ClientSecret: cfg.Secret})
	if err != nil {
		return nil, badConfig
	}
	verifier, err := nap.NewCallerVerifier(base, cfg.ClientID)
	if err != nil {
		return nil, badConfig
	}
	c := &Connection{client: client, Verifier: verifier, byOwner: map[string]User{}, mode: cfg.Mode}
	seen := map[string]bool{}
	for _, entry := range cfg.Users {
		if entry.ReadOnly == nil || !validExternal.MatchString(entry.ExternalID) || len(entry.Owner) > 128 {
			return nil, badConfig
		}
		account := User{Owner: entry.Owner, ExternalID: entry.ExternalID, DisplayName: entry.DisplayName, ReadOnly: *entry.ReadOnly}
		for _, field := range []string{account.Owner, account.ExternalID, account.DisplayName} {
			if field == "" || len(field) > 200 || strings.TrimSpace(field) != field || strings.ContainsAny(field, "\r\n\x00") {
				return nil, badConfig
			}
		}
		if account.ExternalID == "." || account.ExternalID == ".." || seen[account.ExternalID] || c.byOwner[account.Owner].Owner != "" {
			return nil, badConfig
		}
		seen[account.ExternalID] = true
		c.byOwner[account.Owner] = account
	}
	return c, nil
}

func (c *Connection) Users() []User {
	var all []User
	if c != nil {
		for _, u := range c.byOwner {
			all = append(all, u)
		}
	}
	return all
}

func (c *Connection) Access(owner string) (mode string, readOnly bool) {
	if c == nil {
		return "disabled", false
	}
	u, ok := c.byOwner[owner]
	if !ok {
		return "disabled", false
	}
	return c.mode, u.ReadOnly
}

var roles = []string{"writer", "director", "visual", "librarian", "editor", "closeup", "researcher"}

// Only the producer receives user turns. Sub-agents need their own workspaces
// before the first call_agent. Listing history never opens those workspaces.
func (c *Connection) Relay(ctx context.Context, owner, method, route, query string, body []byte) (*http.Response, error) {
	u, ok := c.byOwner[owner]
	if !ok || u.ReadOnly {
		return nil, errors.New("unauthorized account")
	}
	workspace, err := c.client.Ensure(ctx, u.ExternalID, u.DisplayName, "producer")
	if err != nil {
		return nil, err
	}
	if method == http.MethodPost && route == "/workspaces/me/chat" {
		for _, role := range roles {
			if _, err = c.client.Ensure(ctx, u.ExternalID, u.DisplayName, role); err != nil {
				return nil, err
			}
		}
	}
	return c.client.Relay(ctx, u.ExternalID, workspace, method, route, query, body)
}
