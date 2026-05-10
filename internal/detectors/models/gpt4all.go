package models

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/NewProv/Mezzanine/internal/core"
)

type gpt4allDetector struct{}

func (gpt4allDetector) ID() string          { return "models.gpt4all" }
func (gpt4allDetector) Category() string    { return "models" }
func (gpt4allDetector) OSSupport() []string { return []string{"windows", "darwin", "linux"} }

func (gpt4allDetector) Detect(ctx context.Context, sc *core.Context) core.DetectorResult {
	res := core.DetectorResult{DetectorID: "models.gpt4all"}

	var roots []string
	switch runtime.GOOS {
	case "windows":
		roots = []string{filepath.Join(sc.LocalData, "nomic.ai", "GPT4All")}
	case "darwin":
		roots = []string{filepath.Join(sc.Home, "Library", "Application Support", "nomic.ai", "GPT4All")}
	default:
		roots = []string{
			filepath.Join(sc.Home, ".cache", "gpt4all"),
			filepath.Join(sc.Home, ".local", "share", "nomic.ai", "GPT4All"),
		}
	}

	for _, root := range roots {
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
			if ext != ".gguf" && ext != ".bin" {
				return nil
			}
			info, err := d.Info()
			if err != nil || !info.Mode().IsRegular() {
				return nil
			}
			res.Items = append(res.Items, core.Item{
				Kind: "model",
				Name: d.Name(),
				Path: p,
				Size: info.Size(),
				Extra: map[string]any{
					"host":         "gpt4all",
					"format":       strings.TrimPrefix(ext, "."),
					"quantization": parseQuant(d.Name()),
				},
			})
			return nil
		})
	}
	return res
}

func init() { core.Register(gpt4allDetector{}) }
