package agents

import (
	"context"
	"os"
	"path/filepath"
	"runtime"

	"github.com/NewProv/Mezzanine/internal/core"
)

type cursorDetector struct{}

func (cursorDetector) ID() string          { return "agents.cursor" }
func (cursorDetector) Category() string    { return "agents" }
func (cursorDetector) OSSupport() []string { return []string{"windows", "darwin", "linux"} }

func (cursorDetector) Detect(ctx context.Context, sc *core.Context) core.DetectorResult {
	res := core.DetectorResult{DetectorID: "agents.cursor"}

	var appDir string
	switch runtime.GOOS {
	case "windows":
		appDir = filepath.Join(sc.AppData, "Cursor")
	case "darwin":
		appDir = filepath.Join(sc.Home, "Library", "Application Support", "Cursor")
	default:
		appDir = filepath.Join(sc.Home, ".config", "Cursor")
	}
	userDir := filepath.Join(sc.Home, ".cursor")

	appOK := dirExists(appDir)
	userOK := dirExists(userDir)
	if !appOK && !userOK {
		return res
	}
	res.Found = true

	extra := map[string]any{}
	if appOK {
		extra["app_data_dir"] = appDir
	}
	if userOK {
		extra["user_dir"] = userDir
		if i, err := os.Stat(filepath.Join(userDir, "mcp.json")); err == nil {
			extra["mcp_json_size"] = i.Size()
		}
		if entries, err := os.ReadDir(filepath.Join(userDir, "rules")); err == nil {
			extra["rules_count"] = len(entries)
		}
	}

	res.Items = append(res.Items, core.Item{
		Kind:  "agent",
		Name:  "cursor",
		Extra: extra,
	})
	return res
}

func dirExists(p string) bool {
	i, err := os.Stat(p)
	return err == nil && i.IsDir()
}

func init() { core.Register(cursorDetector{}) }
