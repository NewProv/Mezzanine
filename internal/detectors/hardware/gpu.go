package hardware

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/NewProv/Mezzanine/internal/core"
)

type gpuDetector struct{}

func (gpuDetector) ID() string          { return "hardware.gpu" }
func (gpuDetector) Category() string    { return "hardware" }
func (gpuDetector) OSSupport() []string { return []string{"windows", "darwin", "linux"} }

func (gpuDetector) Detect(ctx context.Context, sc *core.Context) core.DetectorResult {
	res := core.DetectorResult{DetectorID: "hardware.gpu"}

	if items, warn := nvidiaSMI(ctx); len(items) > 0 {
		res.Found = true
		res.Items = append(res.Items, items...)
	} else if warn != "" {
		res.Warnings = append(res.Warnings, warn)
	}

	if items := cudaInstalls(sc); len(items) > 0 {
		res.Found = true
		res.Items = append(res.Items, items...)
	}

	if v := runOutput(ctx, "nvcc", "--version"); v != "" {
		res.Items = append(res.Items, core.Item{
			Kind:  "tool",
			Name:  "nvcc",
			Extra: map[string]any{"version": parseNvccVersion(v)},
		})
	}

	if runtime.GOOS == "darwin" {
		if cpu := runOutput(ctx, "sysctl", "-n", "machdep.cpu.brand_string"); strings.Contains(cpu, "Apple") {
			res.Found = true
			res.Items = append(res.Items, core.Item{
				Kind:  "gpu",
				Name:  cpu,
				Extra: map[string]any{"vendor": "apple", "metal": true},
			})
		}
	}

	return res
}

func nvidiaSMI(ctx context.Context) ([]core.Item, string) {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, "nvidia-smi",
		"--query-gpu=name,memory.total,memory.free,driver_version",
		"--format=csv,noheader,nounits").Output()
	if err != nil {
		return nil, "nvidia-smi: " + err.Error()
	}
	var items []core.Item
	scn := bufio.NewScanner(strings.NewReader(string(out)))
	for scn.Scan() {
		f := strings.Split(scn.Text(), ",")
		if len(f) < 4 {
			continue
		}
		memTotal, _ := strconv.Atoi(strings.TrimSpace(f[1]))
		memFree, _ := strconv.Atoi(strings.TrimSpace(f[2]))
		items = append(items, core.Item{
			Kind: "gpu",
			Name: strings.TrimSpace(f[0]),
			Extra: map[string]any{
				"vendor":         "nvidia",
				"vram_total_mb":  memTotal,
				"vram_free_mb":   memFree,
				"driver_version": strings.TrimSpace(f[3]),
			},
		})
	}
	return items, ""
}

var versionRE = regexp.MustCompile(`^v?(\d+\.\d+)`)

func cudaInstalls(sc *core.Context) []core.Item {
	var items []core.Item

	switch sc.OS {
	case "windows":
		root := `C:\Program Files\NVIDIA GPU Computing Toolkit\CUDA`
		entries, err := os.ReadDir(root)
		if err != nil {
			return nil
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			if m := versionRE.FindStringSubmatch(e.Name()); m != nil {
				items = append(items, core.Item{
					Kind:  "cuda_toolkit",
					Name:  "CUDA " + m[1],
					Path:  filepath.Join(root, e.Name()),
					Extra: map[string]any{"version": m[1]},
				})
			}
		}
	case "linux":
		var paths []string
		if m, _ := filepath.Glob("/usr/local/cuda*"); len(m) > 0 {
			paths = append(paths, m...)
		}
		if m, _ := filepath.Glob("/opt/cuda*"); len(m) > 0 {
			paths = append(paths, m...)
		}
		for _, p := range paths {
			base := strings.TrimPrefix(filepath.Base(p), "cuda-")
			ver := ""
			if m := versionRE.FindStringSubmatch(base); m != nil {
				ver = m[1]
			}
			name := "CUDA"
			if ver != "" {
				name = "CUDA " + ver
			}
			items = append(items, core.Item{
				Kind:  "cuda_toolkit",
				Name:  name,
				Path:  p,
				Extra: map[string]any{"version": ver},
			})
		}
	}
	return items
}

func parseNvccVersion(out string) string {
	// nvcc --version emits a 4-line block; the version line looks like:
	// "Cuda compilation tools, release 12.1, V12.1.105"
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "release") {
			parts := strings.Split(line, "release")
			if len(parts) > 1 {
				rest := strings.TrimSpace(parts[1])
				return strings.TrimSuffix(strings.SplitN(rest, ",", 2)[0], ",")
			}
		}
	}
	return ""
}

func runOutput(ctx context.Context, name string, args ...string) string {
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, name, args...).CombinedOutput()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func init() { core.Register(gpuDetector{}) }
