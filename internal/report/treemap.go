// Package report renders a Mezzanine scan into JSON and HTML output.
//
// This file implements the squarified treemap layout (Bruls, Huijssen,
// van Wijk 2000): given a list of weights and a rectangle, it lays out
// tiles whose areas are proportional to weights and whose aspect ratios
// are kept close to 1.
package report

import (
	"math"
	"sort"

	"github.com/NewProv/Mezzanine/internal/core"
)

type Rect struct{ X, Y, W, H float64 }

type Tile struct {
	Item core.Item
	Rect Rect
}

// Squarify lays out items proportionally to Item.Size within container.
// Returns one Tile per non-zero-size item.
func Squarify(items []core.Item, container Rect) []Tile {
	sorted := append([]core.Item(nil), items...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Size > sorted[j].Size })

	cut := len(sorted)
	for i, it := range sorted {
		if it.Size <= 0 {
			cut = i
			break
		}
	}
	sorted = sorted[:cut]
	if len(sorted) == 0 || container.W <= 0 || container.H <= 0 {
		return nil
	}

	var total int64
	for _, it := range sorted {
		total += it.Size
	}
	if total == 0 {
		return nil
	}

	area := container.W * container.H
	weights := make([]float64, len(sorted))
	for i, it := range sorted {
		weights[i] = float64(it.Size) * area / float64(total)
	}

	var tiles []Tile
	squarify(weights, sorted, container, &tiles)
	return tiles
}

func squarify(weights []float64, items []core.Item, r Rect, out *[]Tile) {
	for len(weights) > 0 {
		short := math.Min(r.W, r.H)
		if short <= 0 {
			return
		}
		// Greedily extend the row while it improves worst aspect ratio.
		row := []float64{weights[0]}
		rowItems := []core.Item{items[0]}
		i := 1
		for i < len(weights) {
			cand := append(append([]float64(nil), row...), weights[i])
			if worst(cand, short) > worst(row, short) {
				break
			}
			row = cand
			rowItems = append(rowItems, items[i])
			i++
		}
		r = placeRow(row, rowItems, r, out)
		weights = weights[i:]
		items = items[i:]
	}
}

// worst returns the worst aspect ratio of any tile in `row` when laid along the side `w`.
func worst(row []float64, w float64) float64 {
	if len(row) == 0 {
		return math.Inf(1)
	}
	var sum, mx float64
	mn := math.Inf(1)
	for _, v := range row {
		sum += v
		if v > mx {
			mx = v
		}
		if v < mn {
			mn = v
		}
	}
	if sum == 0 {
		return math.Inf(1)
	}
	s2 := sum * sum
	w2 := w * w
	return math.Max(w2*mx/s2, s2/(w2*mn))
}

// placeRow renders a finalized row along the short side of r and returns the remaining rect.
func placeRow(row []float64, items []core.Item, r Rect, out *[]Tile) Rect {
	var sum float64
	for _, v := range row {
		sum += v
	}
	if r.W >= r.H {
		// Row is a vertical column on the left of r.
		rowW := sum / r.H
		y := r.Y
		for i, w := range row {
			h := w / rowW
			*out = append(*out, Tile{Item: items[i], Rect: Rect{r.X, y, rowW, h}})
			y += h
		}
		return Rect{r.X + rowW, r.Y, r.W - rowW, r.H}
	}
	// Row is a horizontal strip on top of r.
	rowH := sum / r.W
	x := r.X
	for i, w := range row {
		ww := w / rowH
		*out = append(*out, Tile{Item: items[i], Rect: Rect{x, r.Y, ww, rowH}})
		x += ww
	}
	return Rect{r.X, r.Y + rowH, r.W, r.H - rowH}
}
