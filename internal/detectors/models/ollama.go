package models

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/NewProv/Mezzanine/internal/core"
)

type ollamaDetector struct{}

func (ollamaDetector) ID() string          { return "models.ollama" }
func (ollamaDetector) Category() string    { return "models" }
func (ollamaDetector) OSSupport() []string { return []string{"windows", "darwin", "linux"} }

type ollamaModel struct {
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Digest   string    `json:"digest"`
	Modified time.Time `json:"modified_at"`
	Details  struct {
		Format            string `json:"format"`
		Family            string `json:"family"`
		ParameterSize     string `json:"parameter_size"`
		QuantizationLevel string `json:"quantization_level"`
	} `json:"details"`
}

type ollamaTagsResp struct {
	Models []ollamaModel `json:"models"`
}

func (ollamaDetector) Detect(ctx context.Context, sc *core.Context) core.DetectorResult {
	res := core.DetectorResult{DetectorID: "models.ollama"}

	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, "GET", "http://127.0.0.1:11434/api/tags", nil)
	if err != nil {
		res.Err = err.Error()
		return res
	}
	httpRes, err := http.DefaultClient.Do(req)
	if err != nil {
		res.Warnings = append(res.Warnings, "Ollama API not reachable: "+err.Error())
		// TODO: filesystem fallback under sc.Home + "/.ollama/models"
		return res
	}
	defer httpRes.Body.Close()

	var tags ollamaTagsResp
	if err := json.NewDecoder(httpRes.Body).Decode(&tags); err != nil {
		res.Err = "decode: " + err.Error()
		return res
	}

	res.Found = true
	for _, m := range tags.Models {
		res.Items = append(res.Items, core.Item{
			Kind: "model",
			Name: m.Name,
			Size: m.Size,
			Extra: map[string]any{
				"host":           "ollama",
				"digest":         m.Digest,
				"format":         m.Details.Format,
				"family":         m.Details.Family,
				"parameter_size": m.Details.ParameterSize,
				"quantization":   m.Details.QuantizationLevel,
				"modified_at":    m.Modified,
			},
		})
	}
	return res
}

func init() {
	core.Register(ollamaDetector{})
}
