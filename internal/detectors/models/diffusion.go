package models

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/NewProv/Mezzanine/internal/core"
)

type diffusionDetector struct{}

func (diffusionDetector) ID() string          { return "models.diffusion" }
func (diffusionDetector) Category() string    { return "models" }
func (diffusionDetector) OSSupport() []string { return []string{"windows", "darwin", "linux"} }

const (
	diffusionMaxDepth     = 5
	diffusionScanBudget   = 5 * time.Second
	diffusionMinAssetSize = 1 << 20 // 1 MiB — skip tiny config/text files in models dirs
)

// flavorDef identifies a diffusion stack by a co-located file+dir signature.
// Both must exist in the candidate directory to count as a match — this rules out
// false positives on lone main.py / webui.py files in unrelated projects.
type flavorDef struct {
	Name       string
	AnchorFile string
	AnchorDir  string
	SubDirs    []string
}

var diffusionFlavors = []flavorDef{
	{
		Name:       "comfyui",
		AnchorFile: "main.py",
		AnchorDir:  "comfy",
		SubDirs: []string{
			"models/checkpoints", "models/loras", "models/vae", "models/controlnet",
			"models/clip", "models/clip_vision", "models/upscale_models",
			"models/embeddings", "models/hypernetworks", "models/unet",
			"models/diffusion_models", "models/text_encoders", "models/style_models",
			"models/gligen", "models/photomaker", "models/ipadapter",
		},
	},
	{
		Name:       "automatic1111",
		AnchorFile: "webui.py",
		AnchorDir:  "modules",
		SubDirs: []string{
			"models/Stable-diffusion", "models/Lora", "models/VAE",
			"models/ControlNet", "models/ESRGAN", "models/GFPGAN", "models/LDSR",
			"models/hypernetworks", "embeddings",
		},
	},
	{
		Name:       "forge",
		AnchorFile: "webui.py",
		AnchorDir:  "modules_forge",
		SubDirs: []string{
			"models/Stable-diffusion", "models/Lora", "models/VAE",
			"models/ControlNet", "models/svd", "embeddings",
		},
	},
	{
		Name:       "fooocus",
		AnchorFile: "launch.py",
		AnchorDir:  "modules",
		SubDirs: []string{
			"models/checkpoints", "models/loras", "models/vae",
			"models/upscale_models", "models/inpaint", "models/prompt_expansion",
		},
	},
	{
		Name:       "invokeai",
		AnchorFile: "invokeai-web",
		AnchorDir:  "invokeai",
		SubDirs: []string{
			"models/sd-1", "models/sd-2", "models/sdxl", "models/flux",
			"models/lora", "models/vae", "models/controlnet", "models/text_encoder",
		},
	},
}

func (diffusionDetector) Detect(ctx context.Context, sc *core.Context) core.DetectorResult {
	res := core.DetectorResult{DetectorID: "models.diffusion"}

	cctx, cancel := context.WithTimeout(ctx, diffusionScanBudget)
	defer cancel()

	var (
		mu       sync.Mutex
		installs []core.Item
		wg       sync.WaitGroup
	)
	for _, root := range sc.ScanRoots {
		wg.Add(1)
		go func(root string) {
			defer wg.Done()
			core.WalkScanRoot(root, sc.OS, core.WalkOpts{Ctx: cctx, MaxDepth: diffusionMaxDepth},
				func(path string, d fs.DirEntry, depth int) error {
					for _, f := range diffusionFlavors {
						if matchesFlavor(path, f) {
							item := inventoryDiffusion(path, f)
							mu.Lock()
							installs = append(installs, item)
							mu.Unlock()
							return filepath.SkipDir
						}
					}
					return nil
				})
		}(root)
	}
	wg.Wait()

	res.Items = installs
	if len(installs) > 0 {
		res.Found = true
	}
	if cctx.Err() == context.DeadlineExceeded {
		res.Warnings = append(res.Warnings,
			"diffusion scan exceeded 5s budget — results may be incomplete; configure scan_roots to narrow")
	}
	return res
}

func matchesFlavor(dir string, f flavorDef) bool {
	if !fileExists(filepath.Join(dir, f.AnchorFile)) {
		return false
	}
	if !dirExists(filepath.Join(dir, f.AnchorDir)) {
		return false
	}
	return true
}

func fileExists(p string) bool {
	i, err := os.Stat(p)
	return err == nil && i.Mode().IsRegular()
}

func dirExists(p string) bool {
	i, err := os.Stat(p)
	return err == nil && i.IsDir()
}

type catSummary struct {
	Count int   `json:"count"`
	Size  int64 `json:"size_bytes"`
}

func inventoryDiffusion(installPath string, f flavorDef) core.Item {
	cats := map[string]catSummary{}
	var totalSize int64
	var totalFiles int

	for _, sub := range f.SubDirs {
		full := filepath.Join(installPath, filepath.FromSlash(sub))
		info, err := os.Stat(full)
		if err != nil || !info.IsDir() {
			continue
		}
		var c catSummary
		_ = filepath.WalkDir(full, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			i, err := d.Info()
			if err != nil || !i.Mode().IsRegular() {
				return nil
			}
			if i.Size() < diffusionMinAssetSize {
				return nil
			}
			c.Count++
			c.Size += i.Size()
			return nil
		})
		if c.Count > 0 {
			cats[sub] = c
			totalSize += c.Size
			totalFiles += c.Count
		}
	}

	return core.Item{
		Kind: "diffusion_install",
		Name: f.Name,
		Path: installPath,
		Size: totalSize,
		Extra: map[string]any{
			"flavor":      f.Name,
			"total_files": totalFiles,
			"categories":  cats,
		},
	}
}

func init() { core.Register(diffusionDetector{}) }
