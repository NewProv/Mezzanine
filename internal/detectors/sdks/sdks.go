package sdks

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/NewProv/Mezzanine/internal/core"
)

type sdksDetector struct{}

func (sdksDetector) ID() string          { return "sdks" }
func (sdksDetector) Category() string    { return "sdks" }
func (sdksDetector) OSSupport() []string { return []string{"windows", "darwin", "linux"} }

const (
	sdksMaxDepth   = 6
	sdksScanBudget = 8 * time.Second
)

// Python AI packages — matched by exact name in requirements.txt or quoted form in pyproject.toml.
var pythonAIPackages = []string{
	"anthropic", "openai", "google-generativeai", "google-genai",
	"mistralai", "cohere", "groq", "together", "replicate", "ollama",
	"langchain", "langchain-anthropic", "langchain-openai", "langchain-core",
	"llama-index", "llama-index-core", "llamaindex",
	"autogen-agentchat", "pyautogen", "crewai", "instructor",
	"dspy-ai", "guidance", "semantic-kernel", "haystack-ai", "litellm",
}

// Node AI packages — exact match against package.json deps. Entries ending in "/"
// are treated as scope prefixes (any package under that scope is a hit).
var nodeAIPackages = []string{
	"@anthropic-ai/sdk", "openai", "@google/generative-ai", "@google/genai",
	"@mistralai/mistralai", "cohere-ai", "groq-sdk", "replicate", "ollama",
	"ai", "langchain", "@langchain/", "llamaindex", "@llamaindex/",
}

func (sdksDetector) Detect(ctx context.Context, sc *core.Context) core.DetectorResult {
	res := core.DetectorResult{DetectorID: "sdks"}

	cctx, cancel := context.WithTimeout(ctx, sdksScanBudget)
	defer cancel()

	var (
		mu    sync.Mutex
		items []core.Item
		wg    sync.WaitGroup
	)
	for _, root := range sc.ScanRoots {
		wg.Add(1)
		go func(root string) {
			defer wg.Done()
			core.WalkScanRoot(root, sc.OS, core.WalkOpts{Ctx: cctx, MaxDepth: sdksMaxDepth},
				func(path string, d fs.DirEntry, depth int) error {
					if item := tryProject(path); item != nil {
						mu.Lock()
						items = append(items, *item)
						mu.Unlock()
						return filepath.SkipDir
					}
					return nil
				})
		}(root)
	}
	wg.Wait()

	sort.Slice(items, func(i, j int) bool { return items[i].Path < items[j].Path })
	res.Items = items
	if len(items) > 0 {
		res.Found = true
	}
	if cctx.Err() == context.DeadlineExceeded {
		res.Warnings = append(res.Warnings,
			"sdks scan exceeded 8s budget — results may be incomplete; configure scan_roots to narrow")
	}
	return res
}

func tryProject(dir string) *core.Item {
	if pkgs := scanPyproject(filepath.Join(dir, "pyproject.toml")); len(pkgs) > 0 {
		return makeItem(dir, "python", "pyproject.toml", pkgs)
	}
	if pkgs := scanRequirements(dir); len(pkgs) > 0 {
		return makeItem(dir, "python", "requirements.txt", pkgs)
	}
	if pkgs := scanPackageJSON(filepath.Join(dir, "package.json")); len(pkgs) > 0 {
		return makeItem(dir, "node", "package.json", pkgs)
	}
	return nil
}

func makeItem(dir, lang, manifest string, pkgs []string) *core.Item {
	sort.Strings(pkgs)
	return &core.Item{
		Kind: "project",
		Name: filepath.Base(dir),
		Path: dir,
		Extra: map[string]any{
			"language":     lang,
			"manifest":     manifest,
			"ai_packages": pkgs,
		},
	}
}

// scanPyproject does a substring sweep, accepting matches inside quoted strings
// or as a dep specifier (pkg==, pkg>=, etc.). Avoids pulling in a TOML dep.
func scanPyproject(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	text := string(data)
	var found []string
	for _, pkg := range pythonAIPackages {
		patterns := []string{
			`"` + pkg + `"`,
			`'` + pkg + `'`,
			`"` + pkg + `[`, // extras like anthropic[bedrock]
			`'` + pkg + `[`,
			pkg + "==", pkg + ">=", pkg + "<=", pkg + "~=",
		}
		for _, p := range patterns {
			if strings.Contains(text, p) {
				found = append(found, pkg)
				break
			}
		}
	}
	return found
}

func scanRequirements(dir string) []string {
	var paths []string
	if matches, _ := filepath.Glob(filepath.Join(dir, "requirements*.txt")); len(matches) > 0 {
		paths = append(paths, matches...)
	}
	if _, err := os.Stat(filepath.Join(dir, "Pipfile")); err == nil {
		paths = append(paths, filepath.Join(dir, "Pipfile"))
	}

	want := map[string]bool{}
	for _, p := range pythonAIPackages {
		want[p] = true
	}
	hits := map[string]bool{}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if pkg := splitPyDep(line); want[pkg] {
				hits[pkg] = true
			}
		}
	}
	var out []string
	for k := range hits {
		out = append(out, k)
	}
	return out
}

func splitPyDep(line string) string {
	for i, ch := range line {
		switch ch {
		case '[', '=', '>', '<', '~', '!', ' ', '\t', ';':
			return strings.TrimSpace(line[:i])
		}
	}
	return strings.TrimSpace(line)
}

func scanPackageJSON(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var pkg struct {
		Dependencies         map[string]string `json:"dependencies"`
		DevDependencies      map[string]string `json:"devDependencies"`
		PeerDependencies     map[string]string `json:"peerDependencies"`
		OptionalDependencies map[string]string `json:"optionalDependencies"`
	}
	if json.Unmarshal(data, &pkg) != nil {
		return nil
	}

	hits := map[string]bool{}
	check := func(deps map[string]string) {
		for name := range deps {
			for _, ai := range nodeAIPackages {
				if strings.HasSuffix(ai, "/") {
					if strings.HasPrefix(name, ai) {
						hits[ai+"*"] = true
					}
				} else if name == ai {
					hits[ai] = true
				}
			}
		}
	}
	check(pkg.Dependencies)
	check(pkg.DevDependencies)
	check(pkg.PeerDependencies)
	check(pkg.OptionalDependencies)

	var out []string
	for k := range hits {
		out = append(out, k)
	}
	return out
}

func init() { core.Register(sdksDetector{}) }
