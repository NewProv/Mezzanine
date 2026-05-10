package core

import (
	"os"
	"path/filepath"
	"runtime"
)

// Context holds resolved per-OS paths and scan settings.
// Detectors should consult this rather than reading env vars directly,
// so tests can substitute a fixture-rooted Context.
type Context struct {
	Home      string
	AppData   string
	LocalData string
	Cache     string
	OS        string
	Arch      string
	ScanRoots []string
}

func NewContext() (*Context, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	c := &Context{
		Home: home,
		OS:   runtime.GOOS,
		Arch: runtime.GOARCH,
	}
	switch runtime.GOOS {
	case "windows":
		c.AppData = os.Getenv("APPDATA")
		c.LocalData = os.Getenv("LOCALAPPDATA")
		c.Cache = os.Getenv("LOCALAPPDATA")
		c.ScanRoots = []string{`C:\`}
	case "darwin":
		c.AppData = filepath.Join(home, "Library", "Application Support")
		c.LocalData = c.AppData
		c.Cache = filepath.Join(home, "Library", "Caches")
		c.ScanRoots = []string{home}
	default:
		c.AppData = xdg("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
		c.LocalData = xdg("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
		c.Cache = xdg("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
		c.ScanRoots = []string{home}
	}
	return c, nil
}

func xdg(envVar, fallback string) string {
	if v := os.Getenv(envVar); v != "" {
		return v
	}
	return fallback
}
