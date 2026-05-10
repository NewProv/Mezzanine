package models

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/NewProv/Mezzanine/internal/core"
)

type hfDetector struct{}

func (hfDetector) ID() string          { return "models.huggingface" }
func (hfDetector) Category() string    { return "models" }
func (hfDetector) OSSupport() []string { return []string{"windows", "darwin", "linux"} }

// hfCacheRoot resolves the HuggingFace cache hub directory, honoring overrides.
func hfCacheRoot(home string) string {
	if v := os.Getenv("HUGGINGFACE_HUB_CACHE"); v != "" {
		return v
	}
	if v := os.Getenv("HF_HOME"); v != "" {
		return filepath.Join(v, "hub")
	}
	return filepath.Join(home, ".cache", "huggingface", "hub")
}

func (hfDetector) Detect(ctx context.Context, sc *core.Context) core.DetectorResult {
	res := core.DetectorResult{DetectorID: "models.huggingface"}

	root := hfCacheRoot(sc.Home)
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return res
	}
	res.Found = true

	entries, err := os.ReadDir(root)
	if err != nil {
		res.Warnings = append(res.Warnings, "read "+root+": "+err.Error())
		return res
	}

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		var kind, repoID string
		switch {
		case strings.HasPrefix(name, "models--"):
			kind = "model"
			repoID = strings.ReplaceAll(strings.TrimPrefix(name, "models--"), "--", "/")
		case strings.HasPrefix(name, "datasets--"):
			kind = "dataset"
			repoID = strings.ReplaceAll(strings.TrimPrefix(name, "datasets--"), "--", "/")
		case strings.HasPrefix(name, "spaces--"):
			kind = "space"
			repoID = strings.ReplaceAll(strings.TrimPrefix(name, "spaces--"), "--", "/")
		default:
			continue
		}

		repoPath := filepath.Join(root, name)
		size, fileCount, lastMod := repoBlobsSize(repoPath)
		rev := readRefMain(filepath.Join(repoPath, "refs", "main"))

		extra := map[string]any{
			"host":  "huggingface",
			"files": fileCount,
		}
		if rev != "" {
			extra["revision"] = rev
		}
		if !lastMod.IsZero() {
			extra["last_modified"] = lastMod.Format(time.RFC3339)
		}

		res.Items = append(res.Items, core.Item{
			Kind:  kind,
			Name:  repoID,
			Path:  repoPath,
			Size:  size,
			Extra: extra,
		})
	}
	return res
}

// repoBlobsSize sums regular-file sizes under a repo dir. Handles both HF cache layouts:
//   - canonical: data lives in blobs/<sha>, snapshots/<commit>/<file> are symlinks.
//     Lstat reports the symlinks as non-regular, so only blobs are counted. Correct.
//   - direct: blobs/ is empty, snapshots/<commit>/<file> are real files.
//     Snapshots get counted directly. Correct.
//
// We skip refs/ (tiny pointer files) and .no_exist/ (HF "checked but missing" markers).
func repoBlobsSize(repoPath string) (total int64, count int, lastMod time.Time) {
	_ = filepath.WalkDir(repoPath, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			rel, _ := filepath.Rel(repoPath, p)
			top := strings.SplitN(filepath.ToSlash(rel), "/", 2)[0]
			if top == "refs" || top == ".no_exist" {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if info.Mode().IsRegular() {
			total += info.Size()
			count++
			if info.ModTime().After(lastMod) {
				lastMod = info.ModTime()
			}
		}
		return nil
	})
	return
}

func readRefMain(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func init() { core.Register(hfDetector{}) }
