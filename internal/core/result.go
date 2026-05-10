package core

import "time"

type Item struct {
	Kind  string         `json:"kind"`
	Name  string         `json:"name"`
	Path  string         `json:"path,omitempty"`
	Size  int64          `json:"size_bytes,omitempty"`
	Extra map[string]any `json:"extra,omitempty"`
}

type DetectorResult struct {
	DetectorID string        `json:"detector_id"`
	Found      bool          `json:"found"`
	Items      []Item        `json:"items,omitempty"`
	Warnings   []string      `json:"warnings,omitempty"`
	Err        string        `json:"error,omitempty"`
	Duration   time.Duration `json:"-"`
	DurationMS int64         `json:"duration_ms"`
}

type HostInfo struct {
	OS   string `json:"os"`
	Arch string `json:"arch"`
}

type Report struct {
	SchemaVersion string           `json:"schema_version"`
	StartedAt     time.Time        `json:"started_at"`
	DurationMS    int64            `json:"duration_ms"`
	Host          HostInfo         `json:"host"`
	Detectors     []DetectorResult `json:"detectors"`
}
