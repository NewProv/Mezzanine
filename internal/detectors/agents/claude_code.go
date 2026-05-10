package agents

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"

	"github.com/NewProv/Mezzanine/internal/core"
)

type claudeCodeDetector struct{}

func (claudeCodeDetector) ID() string          { return "agents.claude_code" }
func (claudeCodeDetector) Category() string    { return "agents" }
func (claudeCodeDetector) OSSupport() []string { return []string{"windows", "darwin", "linux"} }

// Detect uses ~/.claude/ presence as the primary signal — the CLI binary may not
// be on PATH even on machines with Claude Code fully installed and in active use.
func (claudeCodeDetector) Detect(ctx context.Context, sc *core.Context) core.DetectorResult {
	res := core.DetectorResult{DetectorID: "agents.claude_code"}

	claudeDir := filepath.Join(sc.Home, ".claude")
	info, err := os.Stat(claudeDir)
	if err != nil || !info.IsDir() {
		return res
	}
	res.Found = true

	extra := map[string]any{}

	for _, sub := range []string{"projects", "sessions", "plugins", "agents", "skills", "commands", "backups"} {
		p := filepath.Join(claudeDir, sub)
		if entries, err := os.ReadDir(p); err == nil {
			extra[sub+"_count"] = len(entries)
		}
	}

	if i, err := os.Stat(filepath.Join(sc.Home, ".claude.json")); err == nil {
		extra["claude_json_size"] = i.Size()
	}
	settingsPath := filepath.Join(claudeDir, "settings.json")
	if i, err := os.Stat(settingsPath); err == nil {
		extra["settings_size"] = i.Size()
	}

	// Names of MCP servers configured in settings.json — values not stored.
	if data, err := os.ReadFile(settingsPath); err == nil && len(data) > 0 {
		var s map[string]any
		if json.Unmarshal(data, &s) == nil {
			if mcp, ok := s["mcpServers"].(map[string]any); ok && len(mcp) > 0 {
				names := make([]string, 0, len(mcp))
				for k := range mcp {
					names = append(names, k)
				}
				sort.Strings(names)
				extra["mcp_servers_in_settings"] = names
			}
		}
	}

	res.Items = append(res.Items, core.Item{
		Kind:  "agent",
		Name:  "claude_code",
		Path:  claudeDir,
		Extra: extra,
	})
	return res
}

func init() { core.Register(claudeCodeDetector{}) }
