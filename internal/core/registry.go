package core

import "sync"

var (
	mu        sync.RWMutex
	detectors []Detector
)

// Register adds a detector. Call from package init().
func Register(d Detector) {
	mu.Lock()
	defer mu.Unlock()
	detectors = append(detectors, d)
}

func RegisteredCount() int {
	mu.RLock()
	defer mu.RUnlock()
	return len(detectors)
}

func All() []Detector {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]Detector, len(detectors))
	copy(out, detectors)
	return out
}
