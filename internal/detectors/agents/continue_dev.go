package agents

import (
	"context"
	"os"
	"path/filepath"

	"github.com/NewProv/Mezzanine/internal/core"
)

type continueDetector struct{}

func (continueDetector) ID() string          { return "agents.continue_dev" }
func (continueDetector) Category() string    { return "agents" }
func (continueDetector) OSSupport() []string { return []string{"windows", "darwin", "linux"} }

func (continueDetector) Detect(ctx context.Context, sc *core.Context) core.DetectorResult {
	res := core.DetectorResult{DetectorID: "agents.continue_dev"}

	dir := filepath.Join(sc.Home, ".continue")
	if !dirExists(dir) {
		return res
	}
	res.Found = true

	extra := map[string]any{"config_dir": dir}
	for _, name := range []string{"config.json", "config.yaml", "config.yml"} {
		if i, err := os.Stat(filepath.Join(dir, name)); err == nil {
			extra["config_file"] = name
			extra["config_size"] = i.Size()
			break
		}
	}

	res.Items = append(res.Items, core.Item{
		Kind:  "agent",
		Name:  "continue_dev",
		Path:  dir,
		Extra: extra,
	})
	return res
}

func init() { core.Register(continueDetector{}) }
