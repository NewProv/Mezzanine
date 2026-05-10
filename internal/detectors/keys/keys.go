// Package keys detects API-key environment variable PRESENCE.
//
// REDACTION INVARIANT: this package must never let a key value enter any
// data structure that ends up in the result tree. Values are tested via
// os.Getenv() / os.Environ() but are explicitly discarded. The
// TestRedactionInvariant test enforces this by serializing a result with a
// sentinel value in the env and asserting the value never appears in JSON.
package keys

import (
	"context"
	"os"
	"sort"
	"strings"

	"github.com/NewProv/Mezzanine/internal/core"
)

type keysDetector struct{}

func (keysDetector) ID() string          { return "keys" }
func (keysDetector) Category() string    { return "keys" }
func (keysDetector) OSSupport() []string { return []string{"windows", "darwin", "linux"} }

// known is the explicit list of provider env vars we recognize by name.
// Adding a provider is a one-line change.
var known = []string{
	"ANTHROPIC_API_KEY",
	"AWS_ACCESS_KEY_ID",
	"AZURE_OPENAI_API_KEY",
	"AZURE_OPENAI_ENDPOINT",
	"COHERE_API_KEY",
	"DEEPSEEK_API_KEY",
	"FIREWORKS_API_KEY",
	"GEMINI_API_KEY",
	"GOOGLE_API_KEY",
	"GROQ_API_KEY",
	"HF_TOKEN",
	"HUGGINGFACE_TOKEN",
	"HUGGINGFACEHUB_API_TOKEN",
	"MISTRAL_API_KEY",
	"NVIDIA_API_KEY",
	"OPENAI_API_KEY",
	"OPENROUTER_API_KEY",
	"PERPLEXITY_API_KEY",
	"REPLICATE_API_TOKEN",
	"TOGETHER_API_KEY",
	"XAI_API_KEY",
}

func (keysDetector) Detect(ctx context.Context, sc *core.Context) core.DetectorResult {
	res := core.DetectorResult{DetectorID: "keys"}
	seen := map[string]bool{}

	// Phase 1: explicit known names.
	for _, name := range known {
		if v := os.Getenv(name); v != "" {
			_ = v // discard value — never stored
			res.Items = append(res.Items, core.Item{
				Kind:  "api_key",
				Name:  name,
				Extra: map[string]any{"source": "env", "matched": "known"},
			})
			seen[name] = true
		}
	}

	// Phase 2: pattern fallback for *_API_KEY / *_API_TOKEN we haven't already matched.
	for _, kv := range os.Environ() {
		eq := strings.IndexByte(kv, '=')
		if eq < 0 {
			continue
		}
		name := kv[:eq] // value (kv[eq+1:]) intentionally never read
		if seen[name] {
			continue
		}
		if !(strings.HasSuffix(name, "_API_KEY") || strings.HasSuffix(name, "_API_TOKEN")) {
			continue
		}
		res.Items = append(res.Items, core.Item{
			Kind:  "api_key",
			Name:  name,
			Extra: map[string]any{"source": "env", "matched": "pattern"},
		})
		seen[name] = true
	}

	sort.Slice(res.Items, func(i, j int) bool { return res.Items[i].Name < res.Items[j].Name })
	if len(res.Items) > 0 {
		res.Found = true
	}
	return res
}

func init() { core.Register(keysDetector{}) }
