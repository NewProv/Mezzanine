package report

import (
	"fmt"
	"sort"
	"strings"

	"github.com/NewProv/Mezzanine/internal/core"
)

// Dashboard is the opinionated single-page view model — no tree, no drill-down,
// everything visible at once in a dense card-grid layout.
type Dashboard struct {
	Stats []Stat

	ModelsTotal       int64
	ModelsTotalFmt    string
	ModelsCount       int
	LocalHosts        []HostCard
	DiffusionInstalls []DiffusionCard

	CLIs   []CLIRow
	Agents []AgentRow
	MCP    []MCPRow

	Projects []ProjectRow

	GPUs       []GPUCard
	MLStacks   []StackRow
	HasMLStack bool

	Keys []KeyRow

	NoOps []string // detector IDs with no items
}

type Stat struct {
	Value, Label string
}

type HostCard struct {
	ID, Name, Color string
	Status          string // "(installed, 0 models)" / "(not installed)" / ""
	TotalSizeFmt    string // "" when empty
	TotalSize       int64
	Models          []ModelLeaf
	Empty           bool
}

type ModelLeaf struct {
	Name, SizeFmt, Quant, Path string
}

type DiffusionCard struct {
	Name, Path, TotalSizeFmt string
	TotalSize                int64
	FileCount                int
	Categories               []DiffusionCategory
}

type DiffusionCategory struct {
	Name, SizeFmt string
	Size          int64
	Count         int
}

type CLIRow struct {
	Name, Version, Project, Path string
}

type AgentRow struct {
	Name, Path string
	Details    []KVPair
}

type MCPRow struct {
	Name, Transport string
	Clients         []string
	Disabled        bool
}

type ProjectRow struct {
	Name, Language, Manifest, Path string
	Packages                       []string
}

type GPUCard struct {
	Name, Vendor string
	VRAMTotalMB  int
	VRAMFreeMB   int
	VRAMTotalFmt string
	UsedPct      int // 0..100 for VRAM bar
	Driver       string
}

type StackRow struct {
	Kind, Name, Version, Path string
}

type KeyRow struct {
	Name, Source string
}

type KVPair struct {
	K, V string
}

func BuildDashboard(r core.Report) Dashboard {
	d := Dashboard{}

	// Map detectors → view-model rows.
	hostByID := map[string]*HostCard{
		"ollama":      {ID: "ollama", Name: "Ollama", Color: HostColor("ollama")},
		"huggingface": {ID: "huggingface", Name: "HuggingFace cache", Color: HostColor("huggingface")},
		"lmstudio":    {ID: "lmstudio", Name: "LM Studio", Color: HostColor("lmstudio")},
		"gpt4all":     {ID: "gpt4all", Name: "GPT4All", Color: HostColor("gpt4all")},
		"jan":         {ID: "jan", Name: "Jan", Color: HostColor("jan")},
	}
	hostOrder := []string{"huggingface", "ollama", "lmstudio", "gpt4all", "jan"}

	for _, det := range r.Detectors {
		switch det.DetectorID {
		case "models.ollama":
			fillHost(hostByID["ollama"], det, "ollama")
		case "models.huggingface":
			fillHost(hostByID["huggingface"], det, "huggingface")
		case "models.lmstudio":
			fillHost(hostByID["lmstudio"], det, "lmstudio")
		case "models.gpt4all":
			fillHost(hostByID["gpt4all"], det, "gpt4all")
		case "models.jan":
			fillHost(hostByID["jan"], det, "jan")

		case "models.diffusion":
			for _, it := range det.Items {
				d.DiffusionInstalls = append(d.DiffusionInstalls, buildDiffusionCard(it))
				d.ModelsTotal += it.Size
			}

		case "clis":
			for _, it := range det.Items {
				d.CLIs = append(d.CLIs, CLIRow{
					Name:    it.Name,
					Version: getStr(it.Extra, "version"),
					Project: getStr(it.Extra, "project"),
					Path:    it.Path,
				})
			}

		case "mcp":
			for _, it := range det.Items {
				row := MCPRow{
					Name:      it.Name,
					Transport: getStr(it.Extra, "transport"),
					Clients:   getStrSlice(it.Extra, "clients"),
				}
				if v, ok := it.Extra["disabled"].(bool); ok && v {
					row.Disabled = true
				}
				d.MCP = append(d.MCP, row)
			}

		case "sdks":
			for _, it := range det.Items {
				d.Projects = append(d.Projects, ProjectRow{
					Name:     it.Name,
					Language: getStr(it.Extra, "language"),
					Manifest: getStr(it.Extra, "manifest"),
					Path:     it.Path,
					Packages: getStrSlice(it.Extra, "ai_packages"),
				})
			}

		case "keys":
			for _, it := range det.Items {
				d.Keys = append(d.Keys, KeyRow{
					Name:   it.Name,
					Source: getStr(it.Extra, "source"),
				})
			}

		case "hardware.gpu":
			for _, it := range det.Items {
				switch it.Kind {
				case "gpu":
					gpu := GPUCard{Name: it.Name, Vendor: getStr(it.Extra, "vendor"), Driver: getStr(it.Extra, "driver_version")}
					gpu.VRAMTotalMB = toInt(it.Extra["vram_total_mb"])
					gpu.VRAMFreeMB = toInt(it.Extra["vram_free_mb"])
					if gpu.VRAMTotalMB > 0 {
						used := gpu.VRAMTotalMB - gpu.VRAMFreeMB
						gpu.UsedPct = int(float64(used) / float64(gpu.VRAMTotalMB) * 100)
						gpu.VRAMTotalFmt = FormatBytes(int64(gpu.VRAMTotalMB) * 1024 * 1024)
					}
					d.GPUs = append(d.GPUs, gpu)
				case "cuda_toolkit", "tool":
					d.MLStacks = append(d.MLStacks, StackRow{
						Kind: it.Kind, Name: it.Name, Path: it.Path,
						Version: getStr(it.Extra, "version"),
					})
				}
			}
		}

		if strings.HasPrefix(det.DetectorID, "agents.") {
			for _, it := range det.Items {
				row := AgentRow{Name: prettyAgentName(it.Name), Path: it.Path}
				for _, k := range []string{"projects_count", "sessions_count", "plugins_count", "rules_count", "config_file", "mcp_servers_in_settings"} {
					if v := getStr(it.Extra, k); v != "" {
						row.Details = append(row.Details, KVPair{K: k, V: v})
					}
				}
				d.Agents = append(d.Agents, row)
			}
		}

		// No-ops
		if !det.Found && det.Err == "" && len(det.Warnings) == 0 {
			d.NoOps = append(d.NoOps, det.DetectorID)
		}
	}

	d.HasMLStack = len(d.MLStacks) > 0
	sort.Strings(d.NoOps)

	// Local LLM hosts: order, totals, model lists
	for _, hid := range hostOrder {
		h := hostByID[hid]
		// status text
		switch {
		case len(h.Models) == 0 && h.Status == "":
			h.Empty = true
			h.Status = "(not installed)"
		case len(h.Models) == 0:
			h.Empty = true
		default:
			h.TotalSizeFmt = FormatBytes(h.TotalSize)
			h.Empty = false
		}
		// Sort models by size desc
		sort.Slice(h.Models, func(i, j int) bool { return parseSize(h.Models[i].SizeFmt) > parseSize(h.Models[j].SizeFmt) })
		d.LocalHosts = append(d.LocalHosts, *h)
		d.ModelsTotal += h.TotalSize
		d.ModelsCount += len(h.Models)
	}
	for _, di := range d.DiffusionInstalls {
		d.ModelsCount += di.FileCount
	}
	d.ModelsTotalFmt = FormatBytes(d.ModelsTotal)

	// Sort diffusion installs by size desc
	sort.Slice(d.DiffusionInstalls, func(i, j int) bool { return d.DiffusionInstalls[i].TotalSize > d.DiffusionInstalls[j].TotalSize })

	// Stat strip
	d.Stats = []Stat{
		{d.ModelsTotalFmt, "models"},
		{fmt.Sprintf("%d", d.ModelsCount), "files"},
		{fmt.Sprintf("%d", len(d.CLIs)), "CLIs"},
		{fmt.Sprintf("%d", len(d.Agents)), "agents"},
		{fmt.Sprintf("%d", len(d.MCP)), "MCP"},
		{fmt.Sprintf("%d", len(d.Projects)), "projects"},
		{gpuShortName(d.GPUs), "GPU"},
		{fmt.Sprintf("%d", len(d.Keys)), "keys"},
	}

	return d
}

func fillHost(h *HostCard, det core.DetectorResult, hostID string) {
	for _, it := range det.Items {
		h.Models = append(h.Models, ModelLeaf{
			Name:    it.Name,
			SizeFmt: FormatBytes(it.Size),
			Quant:   getStr(it.Extra, "quantization"),
			Path:    it.Path,
		})
		h.TotalSize += it.Size
	}
	// Distinguish "found but empty" (host installed, 0 models) from "not installed"
	if det.Found && len(det.Items) == 0 {
		h.Status = "(installed, 0 models)"
	}
}

func buildDiffusionCard(it core.Item) DiffusionCard {
	dc := DiffusionCard{
		Name: it.Name, Path: it.Path, TotalSize: it.Size,
		TotalSizeFmt: FormatBytes(it.Size),
	}
	if cats, ok := it.Extra["categories"].(map[string]any); ok {
		names := make([]string, 0, len(cats))
		for k := range cats {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, n := range names {
			cv, ok := cats[n].(map[string]any)
			if !ok {
				continue
			}
			cnt := toInt(cv["count"])
			size := toInt64(cv["size_bytes"])
			dc.FileCount += cnt
			dc.Categories = append(dc.Categories, DiffusionCategory{
				Name: n, Size: size, SizeFmt: FormatBytes(size), Count: cnt,
			})
		}
		sort.Slice(dc.Categories, func(i, j int) bool { return dc.Categories[i].Size > dc.Categories[j].Size })
	}
	return dc
}

func parseSize(s string) int64 {
	var n float64
	var unit string
	fmt.Sscanf(s, "%f %s", &n, &unit)
	mul := int64(1)
	switch unit {
	case "B":
		mul = 1
	case "KB":
		mul = 1024
	case "MB":
		mul = 1024 * 1024
	case "GB":
		mul = 1024 * 1024 * 1024
	case "TB":
		mul = 1024 * 1024 * 1024 * 1024
	}
	return int64(n * float64(mul))
}

func gpuShortName(gpus []GPUCard) string {
	if len(gpus) == 0 {
		return "—"
	}
	g := gpus[0]
	name := g.Name
	// Trim "NVIDIA GeForce " prefix for compactness
	name = strings.TrimPrefix(name, "NVIDIA GeForce ")
	name = strings.TrimPrefix(name, "NVIDIA ")
	return name
}

// prettyAgentName humanizes detector-internal agent IDs ("claude_code") into
// display strings ("Claude Code").
func prettyAgentName(raw string) string {
	switch raw {
	case "claude_code":
		return "Claude Code"
	case "continue_dev":
		return "Continue.dev"
	}
	parts := strings.Split(raw, "_")
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

// toInt and toInt64 coerce JSON-unmarshalled numeric values (which arrive as
// float64) back to integers. Used when reading detector Extra maps.
func toInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	}
	return 0
}

func toInt64(v any) int64 {
	switch x := v.(type) {
	case int:
		return int64(x)
	case int64:
		return x
	case float64:
		return int64(x)
	}
	return 0
}
