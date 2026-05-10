package report

import (
	"math"
	"testing"

	"github.com/NewProv/Mezzanine/internal/core"
)

func TestSquarifyAreasMatchWeights(t *testing.T) {
	items := []core.Item{
		{Name: "big", Size: 10000},
		{Name: "med1", Size: 5000},
		{Name: "med2", Size: 3000},
		{Name: "small1", Size: 1000},
		{Name: "small2", Size: 500},
	}
	container := Rect{0, 0, 200, 100}
	tiles := Squarify(items, container)

	if len(tiles) != len(items) {
		t.Fatalf("expected %d tiles, got %d", len(items), len(tiles))
	}

	var total int64
	for _, it := range items {
		total += it.Size
	}
	containerArea := container.W * container.H

	// Each tile's area should equal its proportional share of container area, within float tolerance.
	for _, ti := range tiles {
		expected := float64(ti.Item.Size) * containerArea / float64(total)
		got := ti.Rect.W * ti.Rect.H
		if math.Abs(got-expected)/expected > 1e-6 {
			t.Errorf("%s: expected area %.2f, got %.2f", ti.Item.Name, expected, got)
		}
	}

	// All tiles must lie within the container.
	for _, ti := range tiles {
		if ti.Rect.X < container.X-1e-6 || ti.Rect.Y < container.Y-1e-6 ||
			ti.Rect.X+ti.Rect.W > container.X+container.W+1e-6 ||
			ti.Rect.Y+ti.Rect.H > container.Y+container.H+1e-6 {
			t.Errorf("%s: tile escapes container: %+v", ti.Item.Name, ti.Rect)
		}
	}
}

func TestSquarifyEmptyInput(t *testing.T) {
	if got := Squarify(nil, Rect{0, 0, 100, 100}); got != nil {
		t.Errorf("expected nil for empty input, got %v", got)
	}
	zeroSize := []core.Item{{Name: "x", Size: 0}}
	if got := Squarify(zeroSize, Rect{0, 0, 100, 100}); got != nil {
		t.Errorf("expected nil for all-zero-size input, got %v", got)
	}
}

func TestFormatBytes(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{1024, "1.00 KB"},
		{1536, "1.50 KB"},
		{1_500_000, "1.43 MB"},
		{1_700_000_000, "1.58 GB"},
		{26_832_211_194, "25.0 GB"},
	}
	for _, c := range cases {
		if got := FormatBytes(c.in); got != c.want {
			t.Errorf("FormatBytes(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}
