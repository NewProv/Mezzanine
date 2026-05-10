package clis

import (
	"context"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/NewProv/Mezzanine/internal/core"
)

type clisDetector struct{}

func (clisDetector) ID() string          { return "clis" }
func (clisDetector) Category() string    { return "clis" }
func (clisDetector) OSSupport() []string { return []string{"windows", "darwin", "linux"} }

type cliSpec struct {
	Bin     string
	Project string
}

// Adding a CLI is a one-line change here.
var knownCLIs = []cliSpec{
	{"claude", "Anthropic Claude Code"},
	{"gemini", "Google gemini-cli"},
	{"codex", "OpenAI Codex CLI"},
	{"aider", "aider-chat"},
	{"llm", "Simon Willison's llm"},
	{"ollama", "Ollama"},
	{"huggingface-cli", "HuggingFace Hub CLI"},
	{"hf", "HuggingFace Hub CLI (new binary)"},
	{"sgpt", "shell-gpt"},
	{"mods", "Charm mods"},
	{"fabric", "fabric"},
	{"chatblade", "chatblade"},
	{"lms", "LM Studio CLI"},
	{"cursor", "Cursor IDE"},
	{"windsurf", "Windsurf IDE"},
	{"code", "VS Code"},
}

func (clisDetector) Detect(ctx context.Context, sc *core.Context) core.DetectorResult {
	res := core.DetectorResult{DetectorID: "clis"}

	// Phase 1: locate via PATH (cheap, sequential).
	type found struct {
		spec cliSpec
		path string
	}
	var hits []found
	for _, c := range knownCLIs {
		if path, err := exec.LookPath(c.Bin); err == nil {
			hits = append(hits, found{c, path})
		}
	}

	// Phase 2: probe versions in parallel — many CLIs (especially Ollama on Windows)
	// have slow startup; serial probing dominates scan time when several are installed.
	items := make([]core.Item, len(hits))
	var wg sync.WaitGroup
	for i := range hits {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			f := hits[i]
			extra := map[string]any{"project": f.spec.Project}
			if v := cliVersion(ctx, f.spec.Bin); v != "" {
				extra["version"] = v
			}
			items[i] = core.Item{
				Kind:  "cli",
				Name:  f.spec.Bin,
				Path:  f.path,
				Extra: extra,
			}
		}(i)
	}
	wg.Wait()

	res.Items = items
	if len(items) > 0 {
		res.Found = true
	}
	return res
}

func cliVersion(ctx context.Context, name string) string {
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, name, "--version").CombinedOutput()
	if err != nil {
		return ""
	}
	return strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0]
}

func init() { core.Register(clisDetector{}) }
