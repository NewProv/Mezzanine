package models

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/NewProv/Mezzanine/internal/core"
)

type lmStudioDetector struct{}

func (lmStudioDetector) ID() string          { return "models.lmstudio" }
func (lmStudioDetector) Category() string    { return "models" }
func (lmStudioDetector) OSSupport() []string { return []string{"windows", "darwin", "linux"} }

func (lmStudioDetector) Detect(ctx context.Context, sc *core.Context) core.DetectorResult {
	res := core.DetectorResult{DetectorID: "models.lmstudio"}

	candidates := []string{
		filepath.Join(sc.Home, ".lmstudio", "models"),
		filepath.Join(sc.Home, ".cache", "lm-studio", "models"),
	}

	for _, root := range candidates {
		info, err := os.Stat(root)
		if err != nil || !info.IsDir() {
			continue
		}
		res.Found = true
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(d.Name()))
			if ext != ".gguf" && ext != ".mlx" {
				return nil
			}
			info, err := d.Info()
			if err != nil || !info.Mode().IsRegular() {
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			parts := strings.Split(filepath.ToSlash(rel), "/")
			publisher, repo := "", ""
			if len(parts) >= 3 {
				publisher = parts[0]
				repo = parts[1]
			}
			res.Items = append(res.Items, core.Item{
				Kind: "model",
				Name: d.Name(),
				Path: p,
				Size: info.Size(),
				Extra: map[string]any{
					"host":         "lmstudio",
					"format":       strings.TrimPrefix(ext, "."),
					"publisher":    publisher,
					"repo":         repo,
					"quantization": parseQuant(d.Name()),
					"cache_root":   root,
				},
			})
			return nil
		})
	}
	return res
}

func init() { core.Register(lmStudioDetector{}) }
