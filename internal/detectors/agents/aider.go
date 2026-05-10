package agents

import (
	"context"
	"os"
	"path/filepath"

	"github.com/NewProv/Mezzanine/internal/core"
)

type aiderDetector struct{}

func (aiderDetector) ID() string          { return "agents.aider" }
func (aiderDetector) Category() string    { return "agents" }
func (aiderDetector) OSSupport() []string { return []string{"windows", "darwin", "linux"} }

func (aiderDetector) Detect(ctx context.Context, sc *core.Context) core.DetectorResult {
	res := core.DetectorResult{DetectorID: "agents.aider"}

	extra := map[string]any{}
	found := false
	for _, name := range []string{".aider.conf.yml", ".aider.input.history", ".aider.chat.history.md"} {
		p := filepath.Join(sc.Home, name)
		if i, err := os.Stat(p); err == nil && i.Mode().IsRegular() {
			extra[name] = i.Size()
			found = true
		}
	}
	if !found {
		return res
	}
	res.Found = true
	res.Items = append(res.Items, core.Item{
		Kind:  "agent",
		Name:  "aider",
		Extra: extra,
	})
	return res
}

func init() { core.Register(aiderDetector{}) }
