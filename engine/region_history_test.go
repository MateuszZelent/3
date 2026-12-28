package engine

import (
	"fmt"
	"math"
	"testing"
)

func TestRegionGridBounds(t *testing.T) {
	g := regionGrid{size: [3]int{4, 2, 2}, cell: [3]float64{2, 3, 5}, sx: 7, sy: -11}
	for z := 0; z < g.size[Z]; z++ {
		for y := 0; y < g.size[Y]; y++ {
			for x := 0; x < g.size[X]; x++ {
				px := 2*(float64(x)-1.5) - g.sx
				py := 3*(float64(y)-0.5) - g.sy
				pz := 5 * (float64(z) - 0.5)
				i, ok := g.index(px, py, pz)
				want := (z*g.size[Y]+y)*g.size[X] + x
				if !ok || i != want {
					t.Fatalf("cell (%d,%d,%d): got %d,%v, want %d", x, y, z, i, ok, want)
				}
			}
		}
	}
	// The lower bound is inclusive and the upper bound exclusive.
	if _, ok := g.index(-4-g.sx, -3-g.sy, -5); !ok {
		t.Fatal("lower corner should be inside")
	}
	for axis := 0; axis < 3; axis++ {
		for _, v := range []float64{-0.25, float64(g.size[axis]), math.NaN(), math.Inf(1)} {
			coord := [3]float64{-g.sx, -g.sy, 0}
			shift := [3]float64{g.sx, g.sy, 0}
			coord[axis] = (v-float64(g.size[axis])*0.5)*g.cell[axis] - shift[axis]
			if _, ok := g.index(coord[X], coord[Y], coord[Z]); ok {
				t.Errorf("axis %d, index %v should be outside", axis, v)
			}
		}
	}
}

func TestRegionIdRejectsOutOfRange(t *testing.T) {
	for _, id := range []int{-1, 256, 257} {
		for name, call := range map[string]func(){
			"region edit":   func() { regions.SetCell(0, 0, 0, id) },
			"magnetization": func() { M.SetRegion(id, nil) },
			"shape":         func() { ShapeFromRegion(id) },
		} {
			t.Run(fmt.Sprintf("%s/%d", name, id), func(t *testing.T) {
				defer func() {
					if _, ok := recover().(UserErr); !ok {
						t.Fatal("expected a recoverable region ID error")
					}
				}()
				call()
			})
		}
	}
}
