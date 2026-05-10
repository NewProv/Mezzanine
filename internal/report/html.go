package report

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"sort"
	"strings"

	"github.com/NewProv/Mezzanine/internal/core"
)

//go:embed report.html.tmpl
var reportTmpl string

// RenderHTML produces a self-contained HTML report (no external assets).
func RenderHTML(report core.Report, version string) ([]byte, error) {
	vm := buildViewModel(report, version)
	tmpl, err := template.New("report").Parse(reportTmpl)
	if err != nil {
		return nil, fmt.Errorf("parse template: %w", err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, vm); err != nil {
		return nil, fmt.Errorf("execute template: %w", err)
	}
	return buf.Bytes(), nil
}

// View model — strict typed shapes for the template.

type viewModel struct {
	Report        core.Report
	Version       string
	ScannedAt     string
	Summary       summary
	Models        []modelRow
	Treemap       []treemapTile
	Legend        []legendEntry
	CLIs          []cliRow
	Agents        []agentRow
	MCP           []mcpRow
	Projects      []projectRow
	Hardware      []hardwareRow
	Keys          []keyRow
	NoOpDetectors []string
	Diagnostics   []diagEntry
}

type summary struct {
	ModelsTotalBytes int64
	ModelsTotalFmt   string
	ModelsCount      int
	CLIsCount        int
	AgentsCount      int
	MCPCount         int
	ProjectsCount    int
	KeysCount        int
}

type modelRow struct {
	Name, Host, SizeFmt, Path, Color string
}
type treemapTile struct {
	X, Y, W, H                     float64
	LabelX, LabelY, SubLabelY      float64
	Color, Name, SizeFmt, Tooltip  string
	ShowLabel, ShowSubLabel        bool
}
type legendEntry struct {
	Host, Color, SizeFmt string
}
type cliRow struct {
	Name, Project, Version, Path string
}
type agentRow struct {
	Name, Path, Notes string
}
type mcpRow struct {
	Name, Transport string
	Clients         []string
}
type projectRow struct {
	Name, Lang, Manifest, Path string
	Packages                   []string
}
type hardwareRow struct {
	Kind, Name, Details string
}
type keyRow struct {
	Name, Source string
}
type diagEntry struct {
	Detector, Message string
}

func buildViewModel(r core.Report, version string) viewModel {
	vm := viewModel{
		Report:    r,
		Version:   version,
		ScannedAt: r.StartedAt.Format("2006-01-02 15:04:05 MST"),
	}

	hostByDetector := map[string]string{
		"models.ollama":      "ollama",
		"models.huggingface": "huggingface",
		"models.lmstudio":    "lmstudio",
		"models.gpt4all":     "gpt4all",
		"models.jan":         "jan",
		"models.diffusion":   "diffusion",
	}

	hostTotals := map[string]int64{}

	for _, d := range r.Detectors {
		switch {
		case strings.HasPrefix(d.DetectorID, "models."):
			host := hostByDetector[d.DetectorID]
			for _, it := range d.Items {
				vm.Models = append(vm.Models, modelRow{
					Name:    it.Name,
					Host:    host,
					SizeFmt: FormatBytes(it.Size),
					Path:    it.Path,
					Color:   HostColor(host),
				})
				vm.Summary.ModelsTotalBytes += it.Size
				vm.Summary.ModelsCount++
				hostTotals[host] += it.Size
			}
		case d.DetectorID == "clis":
			for _, it := range d.Items {
				vm.CLIs = append(vm.CLIs, cliRow{
					Name:    it.Name,
					Project: getStr(it.Extra, "project"),
					Version: getStr(it.Extra, "version"),
					Path:    it.Path,
				})
				vm.Summary.CLIsCount++
			}
		case strings.HasPrefix(d.DetectorID, "agents."):
			for _, it := range d.Items {
				vm.Agents = append(vm.Agents, agentRow{
					Name:  it.Name,
					Path:  it.Path,
					Notes: agentNotes(it),
				})
				vm.Summary.AgentsCount++
			}
		case d.DetectorID == "mcp":
			for _, it := range d.Items {
				vm.MCP = append(vm.MCP, mcpRow{
					Name:      it.Name,
					Transport: getStr(it.Extra, "transport"),
					Clients:   getStrSlice(it.Extra, "clients"),
				})
				vm.Summary.MCPCount++
			}
		case d.DetectorID == "sdks":
			for _, it := range d.Items {
				vm.Projects = append(vm.Projects, projectRow{
					Name:     it.Name,
					Lang:     getStr(it.Extra, "language"),
					Manifest: getStr(it.Extra, "manifest"),
					Packages: getStrSlice(it.Extra, "ai_packages"),
					Path:     it.Path,
				})
				vm.Summary.ProjectsCount++
			}
		case strings.HasPrefix(d.DetectorID, "hardware."):
			for _, it := range d.Items {
				vm.Hardware = append(vm.Hardware, hardwareRow{
					Kind:    it.Kind,
					Name:    it.Name,
					Details: formatExtra(it.Extra),
				})
			}
		case d.DetectorID == "keys":
			for _, it := range d.Items {
				vm.Keys = append(vm.Keys, keyRow{
					Name:   it.Name,
					Source: getStr(it.Extra, "source"),
				})
				vm.Summary.KeysCount++
			}
		}

		// No-op detectors
		if !d.Found && d.Err == "" && len(d.Warnings) == 0 {
			vm.NoOpDetectors = append(vm.NoOpDetectors, d.DetectorID)
		}
		// Diagnostics
		if d.Err != "" {
			vm.Diagnostics = append(vm.Diagnostics, diagEntry{d.DetectorID, "error: " + d.Err})
		}
		for _, w := range d.Warnings {
			vm.Diagnostics = append(vm.Diagnostics, diagEntry{d.DetectorID, "warn: " + w})
		}
	}

	vm.Summary.ModelsTotalFmt = FormatBytes(vm.Summary.ModelsTotalBytes)

	// Sort models largest first.
	sort.Slice(vm.Models, func(i, j int) bool {
		return parseFmtBytes(vm.Models[i].SizeFmt) > parseFmtBytes(vm.Models[j].SizeFmt)
	})

	// Build treemap from model items only — they're the visual centerpiece.
	modelItems := make([]core.Item, 0, len(vm.Models))
	for _, d := range r.Detectors {
		if strings.HasPrefix(d.DetectorID, "models.") {
			for _, it := range d.Items {
				if it.Size > 0 {
					if it.Extra == nil {
						it.Extra = map[string]any{}
					}
					it.Extra["__host"] = hostByDetector[d.DetectorID]
					modelItems = append(modelItems, it)
				}
			}
		}
	}
	const tmW, tmH = 1400.0, 360.0
	tiles := Squarify(modelItems, Rect{0, 0, tmW, tmH})
	for _, t := range tiles {
		host := getStr(t.Item.Extra, "__host")
		tile := treemapTile{
			X: t.Rect.X, Y: t.Rect.Y, W: t.Rect.W, H: t.Rect.H,
			Color:   HostColor(host),
			Name:    t.Item.Name,
			SizeFmt: FormatBytes(t.Item.Size),
			Tooltip: fmt.Sprintf("%s · %s · %s", t.Item.Name, FormatBytes(t.Item.Size), host),
		}
		// Only render text if the tile is large enough to fit it.
		if t.Rect.W >= 80 && t.Rect.H >= 18 {
			tile.ShowLabel = true
			tile.LabelX = t.Rect.X + 6
			tile.LabelY = t.Rect.Y + 14
		}
		if t.Rect.W >= 80 && t.Rect.H >= 32 {
			tile.ShowSubLabel = true
			tile.SubLabelY = t.Rect.Y + 26
		}
		vm.Treemap = append(vm.Treemap, tile)
	}

	// Legend: one entry per host that has any bytes.
	type ht struct{ host string; bytes int64 }
	var hosts []ht
	for h, b := range hostTotals {
		if b > 0 {
			hosts = append(hosts, ht{h, b})
		}
	}
	sort.Slice(hosts, func(i, j int) bool { return hosts[i].bytes > hosts[j].bytes })
	for _, h := range hosts {
		vm.Legend = append(vm.Legend, legendEntry{
			Host: h.host, Color: HostColor(h.host), SizeFmt: FormatBytes(h.bytes),
		})
	}

	sort.Strings(vm.NoOpDetectors)
	return vm
}

func agentNotes(it core.Item) string {
	if it.Extra == nil {
		return ""
	}
	var bits []string
	for _, k := range []string{"projects_count", "sessions_count", "plugins_count", "rules_count", "config_file"} {
		if v, ok := it.Extra[k]; ok {
			bits = append(bits, fmt.Sprintf("%s=%v", k, v))
		}
	}
	return strings.Join(bits, " ")
}

func formatExtra(m map[string]any) string {
	if m == nil {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		if !strings.HasPrefix(k, "__") {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%v", k, m[k]))
	}
	return strings.Join(parts, " · ")
}

func getStr(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
		return fmt.Sprintf("%v", v)
	}
	return ""
}

func getStrSlice(m map[string]any, key string) []string {
	if m == nil {
		return nil
	}
	v, ok := m[key]
	if !ok {
		return nil
	}
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			out = append(out, fmt.Sprintf("%v", e))
		}
		return out
	}
	return nil
}

// parseFmtBytes is a coarse comparator for sorting formatted byte strings.
// Fine for sort stability — exact ordering uses the underlying Size when needed,
// but rows are rebuilt from Items so this is good enough.
func parseFmtBytes(s string) float64 {
	var n float64
	var unit string
	fmt.Sscanf(s, "%f %s", &n, &unit)
	switch unit {
	case "KB":
		n *= 1024
	case "MB":
		n *= 1024 * 1024
	case "GB":
		n *= 1024 * 1024 * 1024
	case "TB":
		n *= 1024 * 1024 * 1024 * 1024
	}
	return n
}
