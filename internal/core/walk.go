package core

import (
	"context"
	"io/fs"
	"path/filepath"
	"strings"
)

// SkipDirsAll lists directory names that should never be descended into,
// regardless of OS. Build artifacts, VCS dirs, virtualenvs, and per-user
// OS data directories that never contain user projects.
var SkipDirsAll = map[string]bool{
	"node_modules": true, ".git": true, ".svn": true, ".hg": true,
	"__pycache__": true, ".tox": true, "target": true, "dist": true,
	"build": true, ".next": true, ".cache": true, ".gradle": true,
	".m2": true, ".cargo": true, "venv": true, ".venv": true, "env": true,
	"AppData": true, "Library": true,
}

// SkipDirsWindowsTop are top-level (depth 1) dirs on a Windows drive that
// are slow to walk and never contain user-managed AI projects or model installs.
var SkipDirsWindowsTop = map[string]bool{
	"Windows": true, "$Recycle.Bin": true, "System Volume Information": true,
	"Program Files": true, "Program Files (x86)": true, "ProgramData": true,
	"PerfLogs": true, "Recovery": true, "Boot": true, "$WinREAgent": true,
	"WindowsApps": true,
}

type WalkOpts struct {
	Ctx      context.Context
	MaxDepth int // 0 = unlimited
}

// WalkScanRoot walks `root` calling visit for every directory that survives the
// standard skip-list rules. visit may return filepath.SkipDir to avoid descending
// into the current dir. Cancellation via opts.Ctx stops the walk promptly.
func WalkScanRoot(root, hostOS string, opts WalkOpts, visit func(path string, d fs.DirEntry, depth int) error) {
	isWindows := hostOS == "windows"
	rootClean := filepath.Clean(root)
	_ = filepath.WalkDir(rootClean, func(path string, d fs.DirEntry, err error) error {
		if opts.Ctx != nil && opts.Ctx.Err() != nil {
			return filepath.SkipAll
		}
		if err != nil || !d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(rootClean, path)
		depth := relDepth(rel)
		if opts.MaxDepth > 0 && depth > opts.MaxDepth {
			return filepath.SkipDir
		}
		if ShouldSkipDir(d.Name(), depth, isWindows) {
			return filepath.SkipDir
		}
		return visit(path, d, depth)
	})
}

// ShouldSkipDir reports whether a directory should be skipped during a walk.
// `name` is the dir's basename, `depth` is its distance from the scan root
// (0 = root itself, 1 = immediate child).
func ShouldSkipDir(name string, depth int, isWindowsRoot bool) bool {
	if depth == 0 {
		return false
	}
	if SkipDirsAll[name] {
		return true
	}
	if len(name) > 1 && strings.HasPrefix(name, ".") {
		return true
	}
	if isWindowsRoot && depth == 1 && SkipDirsWindowsTop[name] {
		return true
	}
	return false
}

func relDepth(rel string) int {
	if rel == "." {
		return 0
	}
	return strings.Count(rel, string(filepath.Separator)) + 1
}
