package models

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/NewProv/Mezzanine/internal/core"
)

type janDetector struct{}

func (janDetector) ID() string          { return "models.jan" }
func (janDetector) Category() string    { return "models" }
func (janDetector) OSSupport() []string { return []string{"windows", "darwin", "linux"} }

func (janDetector) Detect(ctx context.Context, sc *core.Context) core.DetectorResult {
	res := core.DetectorResult{DetectorID: "models.jan"}

	root := filepath.Join(sc.Home, "jan", "models")
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return res
	}
	res.Found = true

	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if ext != ".gguf" {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		modelID := filepath.ToSlash(filepath.Dir(rel))
		res.Items = append(res.Items, core.Item{
			Kind: "model",
			Name: d.Name(),
			Path: p,
			Size: info.Size(),
			Extra: map[string]any{
				"host":         "jan",
				"model_id":     modelID,
				"format":       "gguf",
				"quantization": parseQuant(d.Name()),
			},
		})
		return nil
	})
	return res
}

func init() { core.Register(janDetector{}) }
