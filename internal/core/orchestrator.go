package core

import (
	"context"
	"fmt"
	"runtime/debug"
	"sort"
	"sync"
	"time"
)

// Run executes all registered detectors concurrently and returns a Report.
// Each detector runs in its own goroutine with panic recovery — a single
// detector failure never aborts the scan.
func Run(ctx context.Context, sc *Context) Report {
	start := time.Now()
	ds := All()
	results := make([]DetectorResult, len(ds))

	var wg sync.WaitGroup
	for i, d := range ds {
		if !supports(d, sc.OS) {
			results[i] = DetectorResult{
				DetectorID: d.ID(),
				Warnings:   []string{"unsupported on " + sc.OS},
			}
			continue
		}
		wg.Add(1)
		go func(i int, d Detector) {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					results[i] = DetectorResult{
						DetectorID: d.ID(),
						Err:        fmt.Sprintf("panic: %v\n%s", r, debug.Stack()),
					}
				}
			}()
			t0 := time.Now()
			res := d.Detect(ctx, sc)
			res.DetectorID = d.ID()
			res.Duration = time.Since(t0)
			res.DurationMS = res.Duration.Milliseconds()
			results[i] = res
		}(i, d)
	}
	wg.Wait()

	sort.Slice(results, func(i, j int) bool {
		return results[i].DetectorID < results[j].DetectorID
	})

	return Report{
		SchemaVersion: "0.1",
		StartedAt:     start,
		DurationMS:    time.Since(start).Milliseconds(),
		Host:          HostInfo{OS: sc.OS, Arch: sc.Arch},
		Detectors:     results,
	}
}

func supports(d Detector, os string) bool {
	for _, s := range d.OSSupport() {
		if s == os {
			return true
		}
	}
	return false
}
