package engine

import (
	"image"
	"image/color"
	"testing"

	"github.com/mumax/3/data"
)

func TestImageMaskAlphaAndBounds(t *testing.T) {
	img := image.NewNRGBA(image.Rect(3, 5, 7, 6))
	img.SetNRGBA(3, 5, color.NRGBA{A: 255})
	img.SetNRGBA(4, 5, color.NRGBA{R: 255, G: 255, B: 255, A: 64})
	img.SetNRGBA(5, 5, color.NRGBA{A: 64})
	img.SetNRGBA(6, 5, color.NRGBA{A: 255})
	s := imageMask(img, [3]float64{4, 1, 1})
	for _, x := range []float64{-2, -1.5, 1.5} {
		if !s(x, 0, 0) {
			t.Errorf("missing black pixel at x=%g", x)
		}
	}
	for _, x := range []float64{-2.5, -0.5, 0.5, 2} {
		if s(x, 0, 0) {
			t.Errorf("unexpected material at x=%g", x)
		}
	}
	if s(-1.5, -0.75, 0) || s(-1.5, 0.5, 0) {
		t.Error("image extends outside its vertical bounds")
	}
}

func TestVoxelShapeHalfOpenBounds(t *testing.T) {
	voxel := data.NewSlice(1, [3]int{1, 1, 1})
	voxel.SetScalar(0, 0, 0, 1)
	step := [3]float64{1e-9, 2e-9, 3e-9}
	s := VoxelShape(voxel, step[X], step[Y], step[Z])
	for axis, d := range step {
		for _, x := range []float64{-1, -0.5, 0, 0.5, 1} {
			var p data.Vector
			p[axis] = x * d
			if s(p[X], p[Y], p[Z]) != (x >= -0.5 && x < 0.5) {
				t.Errorf("axis %d, position %g cells", axis, x)
			}
		}
	}
}

func TestRepeatHalfOpenSeams(t *testing.T) {
	source := data.NewSlice(1, [3]int{2, 1, 1})
	source.SetScalar(0, 0, 0, 1)
	repeated := VoxelShape(source, 1, 1, 1).Repeat(2, 0, 0)
	for k := -4; k <= 4; k++ {
		seam := float64(2*k + 1)
		if !repeated(seam, 0, 0) || repeated(seam-0.1, 0, 0) || !repeated(seam+0.1, 0, 0) {
			t.Errorf("wrong half-open period at x=%g", seam)
		}
	}
}
