package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/NewProv/Mezzanine/internal/core"
	"github.com/NewProv/Mezzanine/internal/report"
	_ "github.com/NewProv/Mezzanine/internal/detectors/agents"
	_ "github.com/NewProv/Mezzanine/internal/detectors/clis"
	_ "github.com/NewProv/Mezzanine/internal/detectors/hardware"
	_ "github.com/NewProv/Mezzanine/internal/detectors/keys"
	_ "github.com/NewProv/Mezzanine/internal/detectors/mcp"
	_ "github.com/NewProv/Mezzanine/internal/detectors/models"
	_ "github.com/NewProv/Mezzanine/internal/detectors/sdks"
)

const version = "0.1.0-dev"

// multiFlag captures repeated --root flags into a slice.
type multiFlag []string

func (m *multiFlag) String() string     { return fmt.Sprintf("%v", []string(*m)) }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

func printSummary(r core.Report) {
	var modelsBytes int64
	var modelsCount, agentsCount int
	counts := map[string]int{}
	for _, d := range r.Detectors {
		counts[d.DetectorID] = len(d.Items)
		switch {
		case strings.HasPrefix(d.DetectorID, "models."):
			for _, it := range d.Items {
				modelsBytes += it.Size
				modelsCount++
			}
		case strings.HasPrefix(d.DetectorID, "agents."):
			agentsCount += len(d.Items)
		}
	}
	fmt.Printf("mezzanine v%s · %dms · models %s (%d files) · clis %d · agents %d · mcp %d · projects %d · keys %d\n",
		version, r.DurationMS, report.FormatBytes(modelsBytes), modelsCount,
		counts["clis"], agentsCount, counts["mcp"], counts["sdks"], counts["keys"],
	)
}

func main() {
	var (
		jsonOut     = flag.Bool("json", false, "emit JSON report to stdout")
		htmlOut     = flag.String("html", "", "write HTML report to PATH (e.g. --html report.html)")
		summaryFlag = flag.Bool("summary", false, "print one-line summary to stdout")
		timeoutSec  = flag.Int("timeout", 30, "overall scan timeout in seconds")
		extraRoots  multiFlag
	)
	flag.Var(&extraRoots, "root", "additional scan root, repeatable (e.g. --root D:\\ --root E:\\)")

	flag.Usage = func() {
		fmt.Fprint(os.Stderr, `mezzanine — read-only inventory of AI/LLM artifacts on your machine.

Usage:
  mezzanine [flags]

Flags:
`)
		flag.PrintDefaults()
		fmt.Fprint(os.Stderr, `
Examples:
  mezzanine                            terminal summary, default scan roots
  mezzanine --summary                  one-line summary only
  mezzanine --json > scan.json         machine-readable JSON
  mezzanine --html report.html         self-contained HTML report
  mezzanine --root D:\ --root E:\      add additional drives to scan

Default scan roots:
  Windows: C:\ (with system dirs skipped)
  macOS:   $HOME
  Linux:   $HOME

API keys: only env-var NAMES are read; values are never stored or logged.
`)
	}
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*timeoutSec)*time.Second)
	defer cancel()

	scanCtx, err := core.NewContext()
	if err != nil {
		fmt.Fprintf(os.Stderr, "mezzanine: %v\n", err)
		os.Exit(1)
	}
	scanCtx.ScanRoots = append(scanCtx.ScanRoots, extraRoots...)

	fmt.Fprintf(os.Stderr, "mezzanine %s — running %d detector(s) on %s/%s\n",
		version, core.RegisteredCount(), scanCtx.OS, scanCtx.Arch)

	scanReport := core.Run(ctx, scanCtx)

	if *summaryFlag {
		printSummary(scanReport)
		return
	}

	if *htmlOut != "" {
		html, err := report.RenderHTML(scanReport, version)
		if err != nil {
			fmt.Fprintf(os.Stderr, "mezzanine: html: %v\n", err)
			os.Exit(1)
		}
		if err := os.WriteFile(*htmlOut, html, 0644); err != nil {
			fmt.Fprintf(os.Stderr, "mezzanine: write %s: %v\n", *htmlOut, err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "wrote %s (%d bytes)\n", *htmlOut, len(html))
		return
	}

	if *jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(scanReport); err != nil {
			fmt.Fprintf(os.Stderr, "mezzanine: encode: %v\n", err)
			os.Exit(1)
		}
		return
	}

	fmt.Printf("\nScanned in %d ms\n\n", scanReport.DurationMS)
	for _, r := range scanReport.Detectors {
		status := "ok"
		switch {
		case r.Err != "":
			status = "error: " + r.Err
		case len(r.Warnings) > 0:
			status = "warn: " + r.Warnings[0]
		case !r.Found:
			status = "no items"
		}
		fmt.Printf("  [%-20s] %3d items  %s\n", r.DetectorID, len(r.Items), status)
		for _, it := range r.Items {
			if it.Size > 0 {
				fmt.Printf("                            %-30s %10.2f GB\n",
					it.Name, float64(it.Size)/(1024*1024*1024))
			} else {
				fmt.Printf("                            %s\n", it.Name)
			}
		}
	}
}
