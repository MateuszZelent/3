package engine

import (
	"github.com/mumax/3/cuda"
	"github.com/mumax/3/data"
)

var (
	geomShiftX, geomShiftY                     float64                        // displacement actually applied to the geometry
	TotalShift, TotalYShift                    float64                        // accumulated window shift (X and Y) in meter
	ShiftMagL, ShiftMagR, ShiftMagU, ShiftMagD data.Vector                    // when shifting m, put these value at the left/right edge.
	ShiftM, ShiftGeom, ShiftRegions            bool        = true, true, true // should shift act on magnetization, geometry, regions?
	EdgeCarryShift                             bool        = false            // Use the values of M at the border for the new cells
)

func init() {
	DeclFunc("Shift", Shift, "Shifts the simulation by a signed number of cells along X")
	DeclFunc("YShift", YShift, "Shifts the simulation by a signed number of cells along Y")
	DeclVar("EdgeCarryShift", &EdgeCarryShift, "Whether to use the current magnetization at the border for the cells inserted by Shift (default=false)")
	DeclVar("ShiftMagL", &ShiftMagL, "Upon shift, insert this magnetization from the left")
	DeclVar("ShiftMagR", &ShiftMagR, "Upon shift, insert this magnetization from the right")
	DeclVar("ShiftMagU", &ShiftMagU, "Upon shift, insert this magnetization from the top")
	DeclVar("ShiftMagD", &ShiftMagD, "Upon shift, insert this magnetization from the bottom")
	DeclVar("ShiftM", &ShiftM, "Whether Shift() acts on magnetization")
	DeclVar("ShiftGeom", &ShiftGeom, "Whether Shift() acts on geometry")
	DeclVar("ShiftRegions", &ShiftRegions, "Whether Shift() acts on regions")
	DeclVar("TotalShift", &TotalShift, "Amount by which the simulation has been shifted along the x-axis (m).")
}

// position of the window lab frame
func GetShiftPos() float64  { return -TotalShift }
func GetShiftYPos() float64 { return -TotalYShift }

func geomIndex2Coord(ix, iy, iz int) data.Vector {
	return index2CoordAtShift(ix, iy, iz, geomShiftX, geomShiftY)
}

// shift the simulation window over dx cells in X direction
func Shift(dx int) {
	if dx == 0 {
		return
	}
	distance := float64(dx) * Mesh().CellSize()[X]
	TotalShift += distance
	// Once the whole window is replaced, only the physical offset can grow.
	n := Mesh().Size()[X]
	dx = max(-n, min(n, dx))
	if ShiftM {
		shiftMag(M.Buffer(), dx, X)
	}
	if ShiftRegions {
		regionShiftX += distance
		regions.shift(dx)
	}
	if ShiftGeom {
		geomShiftX += distance
		geometry.shift(dx)
	}
	M.normalize()
}

// shift the simulation window over dy cells in Y direction
func YShift(dy int) {
	if dy == 0 {
		return
	}
	distance := float64(dy) * Mesh().CellSize()[Y]
	TotalYShift += distance
	n := Mesh().Size()[Y]
	dy = max(-n, min(n, dy))
	if ShiftM {
		shiftMag(M.Buffer(), dy, Y)
	}
	if ShiftRegions {
		regionShiftY += distance
		regions.shiftY(dy)
	}
	if ShiftGeom {
		geomShiftY += distance
		geometry.shiftY(dy)
	}
	M.normalize()
}

func shiftMag(m *data.Slice, delta, axis int) {
	shift, carry := cuda.ShiftX, cuda.ShiftEdgeCarryX
	low, high := ShiftMagL, ShiftMagR
	if axis == Y {
		shift, carry = cuda.ShiftY, cuda.ShiftEdgeCarryY
		low, high = ShiftMagD, ShiftMagU
	}
	if EdgeCarryShift {
		// Each kernel decides whether the original edge vector was zero.
		// Keep all three source components intact until the last decision.
		dst := cuda.Buffer(VECTOR, m.Size())
		defer cuda.Recycle(dst)
		for c := range VECTOR {
			carry(dst.Comp(c), m.Comp(c), m.Comp((c+1)%3), m.Comp((c+2)%3), delta, float32(low[c]), float32(high[c]))
		}
		data.Copy(m, dst)
		return
	}
	dst := cuda.Buffer(1, m.Size())
	defer cuda.Recycle(dst)
	for c := range VECTOR {
		shift(dst, m.Comp(c), delta, float32(low[c]), float32(high[c]))
		data.Copy(m.Comp(c), dst)
	}
}
