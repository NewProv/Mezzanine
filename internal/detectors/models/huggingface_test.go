package models

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/NewProv/Mezzanine/internal/core"
)

// TestHFDirectLayout verifies the dual-layout fix: when blobs/ is empty and
// snapshots/<commit>/ contains real files (no symlinks), per-repo size still
// reflects the snapshot files. This is the layout encountered on the dev
// machine during the v0.1 discovery pass.
func TestHFDirectLayout(t *testing.T) {
	tmp := t.TempDir()
	cache := filepath.Join(tmp, ".cache", "huggingface", "hub")
	repo := filepath.Join(cache, "models--testorg--testrepo")
	mustMkdir(t, filepath.Join(repo, "snapshots", "abc123"))
	mustMkdir(t, filepath.Join(repo, "blobs"))
	mustMkdir(t, filepath.Join(repo, "refs"))

	mustWrite(t, filepath.Join(repo, "snapshots", "abc123", "model.bin"), make([]byte, 1024))
	mustWrite(t, filepath.Join(repo, "snapshots", "abc123", "config.json"), []byte(`{"x":1}`))
	mustWrite(t, filepath.Join(repo, "refs", "main"), []byte("abc123"))

	// Clear HF env-var overrides so the detector uses sc.Home.
	t.Setenv("HUGGINGFACE_HUB_CACHE", "")
	t.Setenv("HF_HOME", "")

	sc := &core.Context{Home: tmp, OS: "linux"}
	res := hfDetector{}.Detect(context.Background(), sc)

	if !res.Found {
		t.Fatal("expected found=true")
	}
	if len(res.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(res.Items))
	}
	item := res.Items[0]
	if item.Name != "testorg/testrepo" {
		t.Errorf("name: got %q", item.Name)
	}
	if item.Kind != "model" {
		t.Errorf("kind: got %q", item.Kind)
	}
	const wantSize = int64(1024 + 7) // model.bin + config.json
	if item.Size != wantSize {
		t.Errorf("size: got %d, want %d", item.Size, wantSize)
	}
	if rev, _ := item.Extra["revision"].(string); rev != "abc123" {
		t.Errorf("revision: got %q", rev)
	}
}

// TestHFDatasetsAndSpacesAreCategorized ensures a dataset-prefixed dir is
// reported as kind=dataset, not lumped in with models.
func TestHFDatasetsAndSpacesAreCategorized(t *testing.T) {
	tmp := t.TempDir()
	cache := filepath.Join(tmp, ".cache", "huggingface", "hub")

	dsRepo := filepath.Join(cache, "datasets--squad")
	mustMkdir(t, filepath.Join(dsRepo, "snapshots", "v1"))
	mustWrite(t, filepath.Join(dsRepo, "snapshots", "v1", "data.parquet"), make([]byte, 100))

	t.Setenv("HUGGINGFACE_HUB_CACHE", "")
	t.Setenv("HF_HOME", "")

	sc := &core.Context{Home: tmp, OS: "linux"}
	res := hfDetector{}.Detect(context.Background(), sc)

	if len(res.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(res.Items))
	}
	if res.Items[0].Kind != "dataset" {
		t.Errorf("kind: got %q, want dataset", res.Items[0].Kind)
	}
	if res.Items[0].Name != "squad" {
		t.Errorf("name: got %q, want squad", res.Items[0].Name)
	}
}

// TestHFEmptyOrMissingCacheIsClean checks the no-results case is graceful.
func TestHFEmptyOrMissingCacheIsClean(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HUGGINGFACE_HUB_CACHE", "")
	t.Setenv("HF_HOME", "")
	sc := &core.Context{Home: tmp, OS: "linux"}

	res := hfDetector{}.Detect(context.Background(), sc)
	if res.Found {
		t.Errorf("expected found=false for missing cache")
	}
	if res.Err != "" {
		t.Errorf("unexpected error: %s", res.Err)
	}
}

func mustMkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
}
func mustWrite(t *testing.T, p string, b []byte) {
	t.Helper()
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
