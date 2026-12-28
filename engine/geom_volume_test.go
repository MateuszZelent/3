package engine

import (
	"math"
	"testing"

	"github.com/mumax/3/data"
)

func TestGeomVolumeConservativeRemap(t *testing.T) {
	v := geomVolume{
		size: [3]int{2, 1, 1}, cell: [3]float64{1, 1, 1},
		origin: data.Vector{-1, -0.5, -0.5}, values: []float32{0.25, 0.625},
	}
	tests := []struct {
		center data.Vector
		cell   [3]float64
		want   float32
	}{
		{data.Vector{-0.75, 0, 0}, [3]float64{0.5, 1, 1}, 0.25},
		{data.Vector{-0.25, 0, 0}, [3]float64{0.5, 1, 1}, 0.25},
		{data.Vector{0.25, 0, 0}, [3]float64{0.5, 1, 1}, 0.625},
		{data.Vector{0.75, 0, 0}, [3]float64{0.5, 1, 1}, 0.625},
		{data.Vector{0, 0, 0}, [3]float64{2, 1, 1}, 0.4375},
		{data.Vector{-1, 0, 0}, [3]float64{1, 1, 1}, 0.125},
		{data.Vector{-1.5, 0, 0}, [3]float64{1, 1, 1}, 0},
		{data.Vector{0, 0.5, 0.5}, [3]float64{2, 1, 1}, 0.109375},
	}
	for _, tt := range tests {
		if got := v.fraction(tt.center, tt.cell); math.Abs(float64(got-tt.want)) > 1e-6 {
			t.Errorf("fraction(%v, %v) = %v, want %v", tt.center, tt.cell, got, tt.want)
		}
	}
}

func TestGeomFullSubcellSampling(t *testing.T) {
	island := func(x, y, z float64) bool {
		return (x-0.25)*(x-0.25)+(y-0.25)*(y-0.25) < 0.01
	}
	hole := func(x, y, z float64) bool { return !island(x, y, z) }
	center := data.Vector{}
	cell := [3]float64{1, 1, 1}
	for _, tt := range []struct {
		shape Shape
		want  float32
	}{{island, 0.0625}, {hole, 0.9375}} {
		if got := sampleGeomCell(tt.shape, center, cell, 8); got != tt.want {
			t.Errorf("sampleGeomCell = %v, want %v", got, tt.want)
		}
	}
	if got := sampleGeomCell(island, center, cell, 0); got != 0 {
		t.Errorf("staircase sampling = %v, want 0", got)
	}
}

func TestGeomVolumeAlignedBoundaries(t *testing.T) {
	v := geomVolume{
		size: [3]int{3, 1, 1}, cell: [3]float64{1e-9, 1e-9, 1e-9},
		origin: data.Vector{-1.5e-9, -0.5e-9, -0.5e-9},
		values: []float32{0.25, 0.625, 1},
	}
	for i, want := range []float32{0, 0.25, 0.625, 1, 0} {
		center := data.Vector{float64(i-2) * 1e-9, 0, 0}
		if got := v.fraction(center, v.cell); got != want {
			t.Errorf("cell %d: got %g, want %g", i, got, want)
		}
	}
}
