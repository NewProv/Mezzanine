package agents

import (
	"context"
	"path/filepath"
	"runtime"

	"github.com/NewProv/Mezzanine/internal/core"
)

type windsurfDetector struct{}

func (windsurfDetector) ID() string          { return "agents.windsurf" }
func (windsurfDetector) Category() string    { return "agents" }
func (windsurfDetector) OSSupport() []string { return []string{"windows", "darwin", "linux"} }

func (windsurfDetector) Detect(ctx context.Context, sc *core.Context) core.DetectorResult {
	res := core.DetectorResult{DetectorID: "agents.windsurf"}

	var appDir string
	switch runtime.GOOS {
	case "windows":
		appDir = filepath.Join(sc.AppData, "Windsurf")
	case "darwin":
		appDir = filepath.Join(sc.Home, "Library", "Application Support", "Windsurf")
	default:
		appDir = filepath.Join(sc.Home, ".config", "Windsurf")
	}
	codeiumDir := filepath.Join(sc.Home, ".codeium")

	extra := map[string]any{}
	found := false
	if dirExists(appDir) {
		extra["app_data_dir"] = appDir
		found = true
	}
	if dirExists(codeiumDir) {
		extra["codeium_dir"] = codeiumDir
		found = true
	}
	if !found {
		return res
	}
	res.Found = true
	res.Items = append(res.Items, core.Item{
		Kind:  "agent",
		Name:  "windsurf",
		Extra: extra,
	})
	return res
}

func init() { core.Register(windsurfDetector{}) }
