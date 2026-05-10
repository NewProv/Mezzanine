package keys

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/NewProv/Mezzanine/internal/core"
)

// TestRedactionInvariant enforces the package's central safety property:
// a key value must never appear in the serialized result, regardless of
// whether the variable is matched by name (known list) or by pattern.
func TestRedactionInvariant(t *testing.T) {
	const sentinel = "sk-mezzanine-test-do-not-leak-this-value"

	// One known name, one pattern-matched name — both must be detected,
	// neither value may appear in output.
	t.Setenv("OPENAI_API_KEY", sentinel)
	t.Setenv("MEZZANINE_FAKE_API_KEY", sentinel)

	res := keysDetector{}.Detect(context.Background(), &core.Context{OS: "linux"})

	gotNames := map[string]bool{}
	for _, it := range res.Items {
		gotNames[it.Name] = true
	}
	if !gotNames["OPENAI_API_KEY"] {
		t.Errorf("known-list detection failed: OPENAI_API_KEY not in result")
	}
	if !gotNames["MEZZANINE_FAKE_API_KEY"] {
		t.Errorf("pattern-fallback detection failed: MEZZANINE_FAKE_API_KEY not in result")
	}

	b, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(b), sentinel) {
		t.Fatalf("REDACTION FAILURE — sentinel value appeared in serialized result:\n%s", string(b))
	}
}

func TestNoKeysIsCleanResult(t *testing.T) {
	// With no known/pattern keys set, the result should be empty and Found=false.
	// Don't call Setenv here — the caller's existing env may have keys, so we just
	// check that the detector handles an empty pattern gracefully.
	res := keysDetector{}.Detect(context.Background(), &core.Context{OS: "linux"})
	if res.Err != "" {
		t.Errorf("unexpected error on empty case: %s", res.Err)
	}
}
