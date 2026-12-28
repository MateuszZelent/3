package engine

import (
	"math"
	"testing"

	"github.com/mumax/3/data"
)

func TestUnitMagnetizationRejectsUndefinedDirection(t *testing.T) {
	for _, v := range []data.Vector{{}, {math.NaN(), 1, 0}, {0, math.Inf(1), 0}} {
		func() {
			defer func() {
				if _, ok := recover().(UserErr); !ok {
					t.Errorf("expected input error for %v", v)
				}
			}()
			unitMagnetization(v)
		}()
	}
	if got := unitMagnetization(data.Vector{3, 0, 4}); got != (data.Vector{0.6, 0, 0.8}) {
		t.Fatalf("got %v", got)
	}
}

func TestResizeMagnetizationAtPhysicalCenters(t *testing.T) {
	src := data.NewSlice(3, [3]int{4, 4, 4})
	for i := range src.Host()[0] {
		src.Host()[0][i] = float32(i)
	}
	dst := resampleMagnetization(src, [3]float64{1, 2, 3}, data.NewMesh(8, 8, 8, 1, 2, 3))
	indices := []int{0, 0, 0, 1, 2, 3, 3, 3}
	for z, k := range indices {
		for y, j := range indices {
			for x, i := range indices {
				want := float64(i + 4*j + 16*k)
				if got := dst.Get(0, x, y, z); got != want {
					t.Fatalf("cell (%d,%d,%d) = %g, want %g", x, y, z, got, want)
				}
			}
		}
	}
}
