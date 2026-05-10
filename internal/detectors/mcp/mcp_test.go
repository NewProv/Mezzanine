package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NewProv/Mezzanine/internal/core"
)

// writeJSON creates parent dirs and writes a JSON config file.
func writeJSON(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestParsesAndDedups verifies a server appearing in two clients is reported once
// with both clients listed, AND that env values never leak into the result.
func TestParsesAndDedups(t *testing.T) {
	tmp := t.TempDir()
	cfg := `{
  "mcpServers": {
    "shared-server": {
      "command": "node",
      "args": ["server.js"],
      "env": {"DEBUG_TOKEN": "must-not-leak-into-output"}
    }
  }
}`
	writeJSON(t, filepath.Join(tmp, ".claude", "settings.json"), cfg)
	writeJSON(t, filepath.Join(tmp, "AppData", "Claude", "claude_desktop_config.json"), cfg)

	sc := &core.Context{Home: tmp, AppData: filepath.Join(tmp, "AppData"), OS: "linux"}
	res := mcpDetector{}.Detect(context.Background(), sc)

	if len(res.Items) != 1 {
		t.Fatalf("expected 1 deduped item, got %d", len(res.Items))
	}
	item := res.Items[0]
	if item.Name != "shared-server" {
		t.Errorf("name: got %q", item.Name)
	}

	clients, _ := item.Extra["clients"].([]string)
	if len(clients) != 2 {
		t.Errorf("expected 2 clients, got %v", clients)
	}

	if got := item.Extra["transport"]; got != "stdio" {
		t.Errorf("transport: got %v, want stdio", got)
	}

	keys, _ := item.Extra["env_keys"].([]string)
	if len(keys) != 1 || keys[0] != "DEBUG_TOKEN" {
		t.Errorf("env_keys: got %v", keys)
	}

	// Env values must not appear anywhere in the serialized output.
	j, _ := json.Marshal(item)
	if strings.Contains(string(j), "must-not-leak-into-output") {
		t.Fatalf("env value leaked into output:\n%s", string(j))
	}
}

// TestTransportInference covers the known transport-name variants.
func TestTransportInference(t *testing.T) {
	tmp := t.TempDir()
	cfg := `{
  "mcpServers": {
    "explicit-http":      {"type": "http",            "url": "https://example.com/a"},
    "sse-server":         {"type": "sse",             "url": "https://example.com/b"},
    "streamable":         {"type": "streamable-http", "url": "https://example.com/c"},
    "implicit-http":      {                           "url": "https://example.com/d"},
    "stdio-no-type":      {"command": "uvx", "args": ["mcp-test"]}
  }
}`
	writeJSON(t, filepath.Join(tmp, ".claude", "settings.json"), cfg)

	sc := &core.Context{Home: tmp, AppData: tmp, OS: "linux"}
	res := mcpDetector{}.Detect(context.Background(), sc)

	transports := map[string]string{}
	for _, it := range res.Items {
		transports[it.Name], _ = it.Extra["transport"].(string)
	}
	want := map[string]string{
		"explicit-http": "http",
		"sse-server":    "sse",
		"streamable":    "http",
		"implicit-http": "http",
		"stdio-no-type": "stdio",
	}
	for name, expected := range want {
		if got := transports[name]; got != expected {
			t.Errorf("transport[%s]: got %q, want %q", name, got, expected)
		}
	}
}

// TestDisabledFlagPreserved ensures disabled servers are still reported but flagged.
func TestDisabledFlagPreserved(t *testing.T) {
	tmp := t.TempDir()
	cfg := `{
  "mcpServers": {
    "off-server": {"command": "node", "args": ["x.js"], "disabled": true},
    "on-server":  {"command": "node", "args": ["y.js"]}
  }
}`
	writeJSON(t, filepath.Join(tmp, ".claude", "settings.json"), cfg)
	sc := &core.Context{Home: tmp, AppData: tmp, OS: "linux"}
	res := mcpDetector{}.Detect(context.Background(), sc)

	byName := map[string]core.Item{}
	for _, it := range res.Items {
		byName[it.Name] = it
	}
	if v, ok := byName["off-server"].Extra["disabled"].(bool); !ok || !v {
		t.Errorf("off-server disabled flag missing; extra=%v", byName["off-server"].Extra)
	}
	if _, present := byName["on-server"].Extra["disabled"]; present {
		t.Errorf("on-server should NOT have disabled key set")
	}
}

// TestMissingConfigsAreSilent verifies that absent config files don't generate warnings —
// most users don't have all clients installed.
func TestMissingConfigsAreSilent(t *testing.T) {
	tmp := t.TempDir()
	sc := &core.Context{Home: tmp, AppData: tmp, OS: "linux"}
	res := mcpDetector{}.Detect(context.Background(), sc)
	if len(res.Items) != 0 {
		t.Errorf("expected 0 items, got %d", len(res.Items))
	}
	if len(res.Warnings) != 0 {
		t.Errorf("expected no warnings for missing files, got %v", res.Warnings)
	}
}
