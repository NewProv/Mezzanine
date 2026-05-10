package report

import "fmt"

// FormatBytes pretty-prints a byte count with binary units.
func FormatBytes(b int64) string {
	const k = 1024
	if b < k {
		return fmt.Sprintf("%d B", b)
	}
	units := []string{"KB", "MB", "GB", "TB", "PB"}
	v := float64(b) / k
	u := 0
	for v >= k && u < len(units)-1 {
		v /= k
		u++
	}
	if v < 10 {
		return fmt.Sprintf("%.2f %s", v, units[u])
	}
	if v < 100 {
		return fmt.Sprintf("%.1f %s", v, units[u])
	}
	return fmt.Sprintf("%.0f %s", v, units[u])
}

// HostColor maps a model-host name to a palette color used in the treemap.
func HostColor(host string) string {
	switch host {
	case "ollama":
		return "#4ECDC4"
	case "huggingface":
		return "#FFD93D"
	case "lmstudio":
		return "#95E1D3"
	case "gpt4all":
		return "#C9B1FF"
	case "jan":
		return "#FCB1A6"
	default:
		// Diffusion and unknown hosts share a warm color
		return "#FF6B6B"
	}
}
