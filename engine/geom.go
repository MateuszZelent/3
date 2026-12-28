package engine

import (
	"math"
	"math/rand"

	"github.com/mumax/3/cuda"
	"github.com/mumax/3/data"
	"github.com/mumax/3/httpfs"
	"github.com/mumax/3/oommf"
	"github.com/mumax/3/util"
)

func init() {
	DeclFunc("SetGeom", SetGeom, "Sets the geometry to a given shape")
	DeclFunc("ext_InitGeomFromOVF", InitGeomFromOVF, "Initialize geometry, cell count and cell size given a pattern from OVF")
	DeclVar("EdgeSmooth", &edgeSmooth, "Geometry edge smoothing with edgeSmooth^3 samples per cell, 0=staircase, ~8=very smooth")
	geometry.init()
}

var (
	geometry   geom
	edgeSmooth int = 0 // disabled by default
)

type geom struct {
	info
	buffer   *data.Slice
	shape    Shape
	imported *geomVolume
}

func (g *geom) init() {
	g.buffer = nil
	g.info = info{1, "geom", ""}
	DeclROnly("geom", g, "Cell fill fraction (0..1)")
}

func spaceFill() float64 {
	if geometry.Gpu().IsNil() {
		return 1
	} else {
		return float64(cuda.Sum(geometry.buffer)) / float64(geometry.Mesh().NCell())
	}
}

func (g *geom) Gpu() *data.Slice {
	if g.buffer == nil {
		g.buffer = data.NilSlice(1, g.Mesh().Size())
	}
	return g.buffer
}

func (g *geom) Slice() (*data.Slice, bool) {
	s := g.Gpu()
	if s.IsNil() {
		s := cuda.Buffer(g.NComp(), g.Mesh().Size())
		cuda.Memset(s, 1)
		return s, true
	} else {
		return s, false
	}
}

func (q *geom) EvalTo(dst *data.Slice) { EvalTo(q, dst) }

var _ Quantity = &geometry

func (g *geom) average() []float64 {
	s, r := g.Slice()
	if r {
		defer cuda.Recycle(s)
	}
	return sAverageUniverse(s)
}

func (g *geom) Average() float64 { return g.average()[0] }

func SetGeom(s Shape) {
	geometry.setGeom(s)
}

func isNonEmpty(geomSlice *data.Slice) bool {
	arrDim := geomSlice.Size()

	for z := 0; z < arrDim[Z]; z++ {
		for y := 0; y < arrDim[Y]; y++ {
			for x := 0; x < arrDim[X]; x++ {
				//optimal empty volume check, quit first time you see non-zero value
				if geomSlice.Get(0, x, y, z) != 0 {
					return true
				}
			}
		}
	}

	return false
}

func cleanMagnetization(geomSlice *data.Slice) {
	// M inside geom but previously outside needs to be re-inited
	needupload := false
	geomlist := geomSlice.Host()[0]
	mhost := M.Buffer().HostCopy()
	m := mhost.Host()
	rng := rand.New(rand.NewSource(0))
	for i := range m[0] {
		if geomlist[i] != 0 {
			mx, my, mz := m[X][i], m[Y][i], m[Z][i]
			if mx == 0 && my == 0 && mz == 0 {
				needupload = true
				rnd := randomDir(rng)
				m[X][i], m[Y][i], m[Z][i] = float32(rnd[X]), float32(rnd[Y]), float32(rnd[Z])
			}
		}
	}
	if needupload {
		data.Copy(M.Buffer(), mhost)
	}

	M.normalize() // removes m outside vol
}

func InitGeomFromOVF(fname string) {
	in, err := httpfs.Open(fname)
	util.FatalErr(err)
	defer in.Close()
	geomSlice, meta, err := oommf.Read(in)
	util.FatalErr(err)
	arrDim := geomSlice.Size()
	step := meta.CellSize

	//check the geometry file for sanity
	if geomSlice.NComp() != 1 {
		util.Fatal("Geometry initialization file should have point dimension of 1!")
	}
	if !isNonEmpty(geomSlice) {
		util.Fatal("ext_InitGeomFromOVF: provided geometry is completely empty!")
	}

	// Geometry values represent cell volume fractions.
	for _, v := range geomSlice.Host()[0] {
		if math.IsNaN(float64(v)) || v < 0 || v > 1 {
			util.Fatal("ext_InitGeomFromOVF: geometry values must be finite fractions between 0 and 1")
		}
	}
	// Set the mesh before capturing the source's physical coordinates.
	SetMesh(arrDim[X], arrDim[Y], arrDim[Z],
		step[X], step[Y], step[Z], 0, 0, 0)

	SetBusy(true)
	defer SetBusy(false)
	origin := geomIndex2Coord(0, 0, 0)
	for axis := range origin {
		origin[axis] -= step[axis] / 2
	}
	geometry.imported = &geomVolume{
		size: arrDim, cell: step, origin: origin,
		values: append([]float32(nil), geomSlice.Host()[0]...),
	}
	geometry.shape = nil
	if geometry.Gpu().IsNil() {
		geometry.buffer = cuda.NewSlice(1, arrDim)
	}
	data.Copy(geometry.buffer, geomSlice)
	cleanMagnetization(geomSlice)
}

func (g *geom) setGeom(s Shape) {
	if s == nil {
		s = universe
	}
	// A newly supplied shape uses the current scripting coordinates, even
	// when ShiftGeom has been disabled for some earlier window shifts.
	dx, dy := geomShiftX-TotalShift, geomShiftY-TotalYShift
	g.shape = func(x, y, z float64) bool { return s(x+dx, y+dy, z) }
	g.imported = nil
	g.renderGeom()
}

func (geometry *geom) renderGeom() {
	SetBusy(true)
	defer SetBusy(false)

	arg("EdgeSmooth", edgeSmooth >= 0)
	if geometry.Gpu().IsNil() {
		geometry.buffer = cuda.NewSlice(1, geometry.Mesh().Size())
	}

	host := data.NewSlice(1, geometry.Gpu().Size())
	v := host.Scalars()
	n := geometry.Mesh().Size()
	progress, progmax := 0, n[Y]*n[Z]
	var ok bool
	for iz := 0; iz < n[Z]; iz++ {
		for iy := 0; iy < n[Y]; iy++ {
			progress++
			util.Progress(progress, progmax, "Initializing geometry")
			for ix := 0; ix < n[X]; ix++ {
				// Full subcell sampling also detects islands and holes that
				// miss the center and corners of a cell.
				v[iz][iy][ix] = geometry.cellVolume(ix, iy, iz)
				ok = ok || v[iz][iy][ix] != 0
			}
		}
	}

	if !ok {
		util.Fatal("SetGeom: geometry completely empty")
	}

	data.Copy(geometry.buffer, host)

	cleanMagnetization(host)
}

// geomVolume is the original piecewise-constant OVF geometry. Keeping the
// source avoids cumulative interpolation errors across repeated mesh changes.
type geomVolume struct {
	size   [3]int
	cell   [3]float64
	origin data.Vector // lower corner in the geometry coordinate frame
	values []float32
}

// fraction integrates the source cell fractions over the destination cell.
func (v *geomVolume) fraction(center data.Vector, cell [3]float64) float32 {
	var lo, hi [3]float64
	var first, last [3]int
	denom := 1.0
	for axis := range lo {
		lo[axis] = (center[axis] - cell[axis]/2 - v.origin[axis]) / v.cell[axis]
		hi[axis] = (center[axis] + cell[axis]/2 - v.origin[axis]) / v.cell[axis]
		// Adjacent grids often reach an exact source boundary through
		// different floating-point expressions. Snap roundoff to that boundary.
		scale := (math.Abs(center[axis]) + cell[axis]/2 + math.Abs(v.origin[axis])) / v.cell[axis]
		lo[axis] = snapGeomGridCoordinate(lo[axis], scale)
		hi[axis] = snapGeomGridCoordinate(hi[axis], scale)
		denom *= cell[axis] / v.cell[axis]
		first[axis] = max(0, int(math.Floor(lo[axis])))
		last[axis] = min(v.size[axis], int(math.Ceil(hi[axis])))
	}
	var sum float64
	for z := first[Z]; z < last[Z]; z++ {
		wz := max(0, min(hi[Z], float64(z+1))-max(lo[Z], float64(z)))
		for y := first[Y]; y < last[Y]; y++ {
			wy := max(0, min(hi[Y], float64(y+1))-max(lo[Y], float64(y)))
			for x := first[X]; x < last[X]; x++ {
				wx := max(0, min(hi[X], float64(x+1))-max(lo[X], float64(x)))
				sum += wx * wy * wz * float64(v.values[data.Index(v.size, x, y, z)])
			}
		}
	}
	return float32(min(1, max(0, sum/denom)))
}

func snapGeomGridCoordinate(q, scale float64) float64 {
	nearest := math.Round(q)
	tolerance := 16 * (math.Nextafter(1, 2) - 1) * max(1, scale, math.Abs(q))
	if math.Abs(q-nearest) <= tolerance {
		return nearest
	}
	return q
}

// resize rebuilds analytic geometry or conservatively remaps an OVF source.
func (g *geom) resize() {
	g.buffer.Free()
	g.buffer = data.NilSlice(1, Mesh().Size())
	if g.imported != nil {
		g.buffer = cuda.NewSlice(1, Mesh().Size())
		host := data.NewSlice(1, Mesh().Size())
		n := Mesh().Size()
		for z := 0; z < n[Z]; z++ {
			for y := 0; y < n[Y]; y++ {
				for x := 0; x < n[X]; x++ {
					host.Set(0, x, y, z, float64(g.imported.fraction(geomIndex2Coord(x, y, z), Mesh().CellSize())))
				}
			}
		}
		data.Copy(g.buffer, host)
		cleanMagnetization(host)
		return
	}
	// A nil shape denotes the default, fully filled geometry.
	if g.shape != nil {
		g.renderGeom()
	}
}

// Sample the centers of edgeSmooth^3 subcells, or the cell center when disabled.
func (g *geom) cellVolume(ix, iy, iz int) float32 {
	return sampleGeomCell(g.shape, geomIndex2Coord(ix, iy, iz), Mesh().CellSize(), edgeSmooth)
}

func sampleGeomCell(s Shape, r data.Vector, c [3]float64, samples int) float32 {
	if s == nil {
		return 1
	}
	if samples == 0 {
		if s(r[X], r[Y], r[Z]) {
			return 1
		}
		return 0
	}
	S := float64(samples)
	var count float64
	for x := 0; x < samples; x++ {
		dx := c[X] * ((float64(x)+0.5)/S - 0.5)
		for y := 0; y < samples; y++ {
			dy := c[Y] * ((float64(y)+0.5)/S - 0.5)
			for z := 0; z < samples; z++ {
				dz := c[Z] * ((float64(z)+0.5)/S - 0.5)
				if s(r[X]+dx, r[Y]+dy, r[Z]+dz) {
					count++
				}
			}
		}
	}
	return float32(count / (S * S * S))
}

func (g *geom) GetCell(ix, iy, iz int) float64 {
	s := g.Gpu()
	data.Index(s.Size(), ix, iy, iz) // validate even for the implicit full mask
	if s.IsNil() {
		return 1
	}
	return float64(cuda.GetCell(s, 0, ix, iy, iz))
}

func (g *geom) shiftedCellVolume(ix, iy, iz int) float32 {
	if g.imported != nil {
		return g.imported.fraction(geomIndex2Coord(ix, iy, iz), Mesh().CellSize())
	}
	return g.cellVolume(ix, iy, iz)
}

func (g *geom) shift(dx int) {
	if dx == 0 || g == nil || g.buffer.IsNil() {
		return
	}
	s2 := cuda.Buffer(1, g.Mesh().Size())
	defer cuda.Recycle(s2)
	cuda.ShiftX(s2, g.buffer, dx, 1, 1)
	data.Copy(g.buffer, s2)
	n := Mesh().Size()
	x1, x2 := shiftDirtyRange(dx, X)
	for z := 0; z < n[Z]; z++ {
		for y := 0; y < n[Y]; y++ {
			for x := x1; x < x2; x++ {
				cuda.SetCell(g.buffer, 0, x, y, z, g.shiftedCellVolume(x, y, z))
			}
		}
	}
}

func (g *geom) shiftY(dy int) {
	if dy == 0 || g == nil || g.buffer.IsNil() {
		return
	}
	s2 := cuda.Buffer(1, g.Mesh().Size())
	defer cuda.Recycle(s2)
	cuda.ShiftY(s2, g.buffer, dy, 1, 1)
	data.Copy(g.buffer, s2)
	n := Mesh().Size()
	y1, y2 := shiftDirtyRange(dy, Y)
	for z := 0; z < n[Z]; z++ {
		for x := 0; x < n[X]; x++ {
			for y := y1; y < y2; y++ {
				cuda.SetCell(g.buffer, 0, x, y, z, g.shiftedCellVolume(x, y, z))
			}
		}
	}
}

// Range of newly exposed cells after shifting by d cells.
func shiftDirtyRange(d, comp int) (int, int) {
	n := Mesh().Size()[comp]
	if d < 0 {
		return n + max(d, -n), n
	}
	return 0, min(d, n)
}

func (g *geom) Mesh() *data.Mesh { return Mesh() }
