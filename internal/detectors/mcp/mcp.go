package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/NewProv/Mezzanine/internal/core"
)

type mcpDetector struct{}

func (mcpDetector) ID() string          { return "mcp" }
func (mcpDetector) Category() string    { return "mcp" }
func (mcpDetector) OSSupport() []string { return []string{"windows", "darwin", "linux"} }

// Server entry as it appears in any MCP config file. Different clients use
// slightly different field names (type vs transport, etc.) — accept all.
type rawServer struct {
	Command   string            `json:"command"`
	Args      []string          `json:"args"`
	Env       map[string]string `json:"env"`
	URL       string            `json:"url"`
	Type      string            `json:"type"`
	Transport string            `json:"transport"`
	Disabled  bool              `json:"disabled"`
}

type rawConfig struct {
	McpServers map[string]rawServer `json:"mcpServers"`
}

// merged represents one logical server found across one or more clients.
type merged struct {
	Name      string
	Command   string
	Args      []string
	EnvKeys   []string
	URL       string
	Transport string
	Disabled  bool
	Clients   []string
}

func (mcpDetector) Detect(ctx context.Context, sc *core.Context) core.DetectorResult {
	res := core.DetectorResult{DetectorID: "mcp"}

	sources := map[string]string{
		"claude_code":    filepath.Join(sc.Home, ".claude", "settings.json"),
		"claude_desktop": filepath.Join(sc.AppData, "Claude", "claude_desktop_config.json"),
		"cursor_global":  filepath.Join(sc.Home, ".cursor", "mcp.json"),
		"continue":       filepath.Join(sc.Home, ".continue", "config.json"),
	}

	dedup := map[string]*merged{}
	for client, path := range sources {
		servers, warn := readMCPSource(path)
		if warn != "" {
			res.Warnings = append(res.Warnings, client+": "+warn)
		}
		for name, s := range servers {
			m := merged{
				Name:     name,
				Command:  s.Command,
				Args:     s.Args,
				URL:      s.URL,
				Disabled: s.Disabled,
			}
			for k := range s.Env {
				m.EnvKeys = append(m.EnvKeys, k)
			}
			sort.Strings(m.EnvKeys)
			m.Transport = inferTransport(s)
			key := dedupKey(m)
			if existing, ok := dedup[key]; ok {
				existing.Clients = append(existing.Clients, client)
			} else {
				m.Clients = []string{client}
				dedup[key] = &m
			}
		}
	}

	for _, m := range dedup {
		sort.Strings(m.Clients)
		extra := map[string]any{
			"transport": m.Transport,
			"clients":   m.Clients,
		}
		if m.Command != "" {
			extra["command"] = m.Command
		}
		if len(m.Args) > 0 {
			extra["args"] = m.Args
		}
		if len(m.EnvKeys) > 0 {
			extra["env_keys"] = m.EnvKeys
		}
		if m.URL != "" {
			extra["url"] = m.URL
		}
		if m.Disabled {
			extra["disabled"] = true
		}
		res.Items = append(res.Items, core.Item{
			Kind:  "mcp_server",
			Name:  m.Name,
			Extra: extra,
		})
	}
	sort.Slice(res.Items, func(i, j int) bool { return res.Items[i].Name < res.Items[j].Name })
	if len(res.Items) > 0 {
		res.Found = true
	}
	return res
}

// readMCPSource is silent on missing files (normal — most users don't have all clients)
// but reports parse errors as warnings so users notice broken configs.
func readMCPSource(path string) (map[string]rawServer, string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, ""
	}
	var cfg rawConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, "parse error: " + err.Error()
	}
	return cfg.McpServers, ""
}

func dedupKey(m merged) string {
	h := sha256.New()
	h.Write([]byte(m.Command))
	h.Write([]byte{0})
	for _, a := range m.Args {
		h.Write([]byte(a))
		h.Write([]byte{0})
	}
	h.Write([]byte{1})
	for _, k := range m.EnvKeys {
		h.Write([]byte(k))
		h.Write([]byte{0})
	}
	h.Write([]byte{2})
	h.Write([]byte(m.URL))
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// inferTransport normalizes the various transport-naming conventions used by
// different MCP clients into one of: "stdio", "sse", "http".
func inferTransport(s rawServer) string {
	t := s.Transport
	if t == "" {
		t = s.Type
	}
	switch t {
	case "stdio":
		return "stdio"
	case "sse":
		return "sse"
	case "http", "streamable-http", "streamableHttp", "streamable_http":
		return "http"
	case "":
		// No explicit transport — infer from shape.
		if strings.HasPrefix(s.URL, "http") {
			return "http"
		}
		return "stdio"
	default:
		return t
	}
}

func init() { core.Register(mcpDetector{}) }
