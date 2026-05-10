package models

import (
	"regexp"
	"strings"
)

var quantRE = regexp.MustCompile(`^(?:[QIF][0-9]+(?:_[0-9KSML]+)*|F16|F32|FP16|BF16)$`)

// parseQuant pulls a GGUF/MLX-style quantization tag from a filename.
// e.g. "Llama-3.2-3B-Instruct-Q4_K_M.gguf" -> "Q4_K_M"
func parseQuant(filename string) string {
	base := strings.TrimSuffix(filename, "."+strings.ToLower(extOf(filename)))
	for _, p := range strings.FieldsFunc(base, func(r rune) bool {
		return r == '-' || r == '.' || r == '_' && false // dashes and dots only
	}) {
		if quantRE.MatchString(strings.ToUpper(p)) {
			return strings.ToUpper(p)
		}
	}
	return ""
}

func extOf(name string) string {
	for i := len(name) - 1; i >= 0; i-- {
		if name[i] == '.' {
			return name[i+1:]
		}
		if name[i] == '/' || name[i] == '\\' {
			break
		}
	}
	return ""
}
