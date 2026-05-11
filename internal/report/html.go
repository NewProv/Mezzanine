package report

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"strings"

	"github.com/NewProv/Mezzanine/internal/core"
)

//go:embed report.html.tmpl
var reportTmpl string

//go:embed assets/report.css
var reportCSS string

//go:embed assets/report.js
var reportJS string

// RenderHTML produces a self-contained dashboard HTML report (no external assets).
func RenderHTML(report core.Report, version string) ([]byte, error) {
	d := BuildDashboard(report)

	// Treemap data is just the model items with size > 0 (single source of size truth).
	type treemapDatum struct {
		Name  string `json:"name"`
		Size  int64  `json:"size"`
		Host  string `json:"host"`
		Color string `json:"color"`
	}
	var tm []treemapDatum
	for _, host := range d.LocalHosts {
		for _, m := range host.Models {
			tm = append(tm, treemapDatum{Name: m.Name, Size: parseSize(m.SizeFmt), Host: host.Name, Color: host.Color})
		}
	}
	for _, di := range d.DiffusionInstalls {
		tm = append(tm, treemapDatum{Name: di.Name, Size: di.TotalSize, Host: "diffusion", Color: HostColor("diffusion")})
	}
	tmJSON, err := json.Marshal(tm)
	if err != nil {
		return nil, fmt.Errorf("marshal treemap: %w", err)
	}

	vm := struct {
		Report      core.Report
		Version     string
		ScannedAt   string
		D           Dashboard
		CSS         template.CSS
		JS          template.JS
		TreemapJSON template.JS
	}{
		Report:      report,
		Version:     version,
		ScannedAt:   report.StartedAt.Format("2006-01-02 15:04:05 MST"),
		D:           d,
		CSS:         template.CSS(reportCSS),
		JS:          template.JS(reportJS),
		TreemapJSON: template.JS(tmJSON),
	}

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

// ---- Extra-map helpers used by dashboard.go and tree.go ----

func getStr(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[key]; ok {
		switch x := v.(type) {
		case string:
			return x
		case []string:
			return strings.Join(x, ", ")
		default:
			return fmt.Sprintf("%v", v)
		}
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
