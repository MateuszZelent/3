package engine

import (
	"math"
	"reflect"

	"github.com/mumax/3/cuda"
	"github.com/mumax/3/data"
	"github.com/mumax/3/util"
)

var M magnetization // reduced magnetization (unit length)

func init() { DeclLValue("m", &M, `Reduced magnetization (unit length)`) }

// Special buffered quantity to store magnetization
// makes sure it's normalized etc.
type magnetization struct {
	buffer_ *data.Slice
}

func (m *magnetization) Mesh() *data.Mesh    { return Mesh() }
func (m *magnetization) NComp() int          { return 3 }
func (m *magnetization) Name() string        { return "m" }
func (m *magnetization) Unit() string        { return "" }
func (m *magnetization) Buffer() *data.Slice { return m.buffer_ } // todo: rename Gpu()?

func (m *magnetization) Comp(c int) ScalarField  { return Comp(m, c) }
func (m *magnetization) SetValue(v interface{})  { m.SetInShape(nil, v.(Config)) }
func (m *magnetization) InputType() reflect.Type { return reflect.TypeOf(Config(nil)) }
func (m *magnetization) Type() reflect.Type      { return reflect.TypeOf(new(magnetization)) }
func (m *magnetization) Eval() interface{}       { return m }
func (m *magnetization) average() []float64      { return sAverageMagnet(M.Buffer()) }
func (m *magnetization) Average() data.Vector    { return unslice(m.average()) }
func (m *magnetization) normalize()              { cuda.Normalize(m.Buffer(), geometry.Gpu()) }

// allocate storage (not done by init, as mesh size may not yet be known then)
func (m *magnetization) alloc() {
	m.buffer_ = cuda.NewSlice(3, m.Mesh().Size())
	m.Set(RandomMag()) // sane starting config
}

func (b *magnetization) SetArray(src *data.Slice) {
	if src.Size() != b.Mesh().Size() {
		src = data.Resample(src, b.Mesh().Size())
	}
	data.Copy(b.Buffer(), src)
	b.normalize()
}

func (m *magnetization) Set(c Config) {
	checkMesh()
	m.SetInShape(nil, c)
}

func (m *magnetization) LoadFile(fname string) {
	m.SetArray(LoadFile(fname))
}

func (m *magnetization) Slice() (s *data.Slice, recycle bool) {
	return m.Buffer(), false
}

func (m *magnetization) EvalTo(dst *data.Slice) {
	data.Copy(dst, m.buffer_)
}

func (m *magnetization) Region(r int) *vOneReg { return vOneRegion(m, r) }

func (m *magnetization) String() string { return util.Sprint(m.Buffer().HostCopy()) }

// Set the value of one cell.
func (m *magnetization) SetCell(ix, iy, iz int, v data.Vector) {
	if geometry.GetCell(ix, iy, iz) == 0 {
		return
	}
	v = unitMagnetization(v)
	for c := 0; c < 3; c++ {
		cuda.SetCell(m.Buffer(), c, ix, iy, iz, float32(v[c]))
	}
}

func unitMagnetization(v data.Vector) data.Vector {
	length := math.Hypot(math.Hypot(v[X], v[Y]), v[Z])
	if !(length > 0) || math.IsInf(length, 0) {
		panic(UserErr("magnetization must have a finite, nonzero length"))
	}
	return data.Vector{v[X] / length, v[Y] / length, v[Z] / length}
}

// Get the value of one cell.
func (m *magnetization) GetCell(ix, iy, iz int) data.Vector {
	mx := float64(cuda.GetCell(m.Buffer(), X, ix, iy, iz))
	my := float64(cuda.GetCell(m.Buffer(), Y, ix, iy, iz))
	mz := float64(cuda.GetCell(m.Buffer(), Z, ix, iy, iz))
	return Vector(mx, my, mz)
}

func (m *magnetization) Quantity() []float64 { return slice(m.Average()) }

// Sets the magnetization inside the shape
func (m *magnetization) SetInShape(region Shape, conf Config) {
	checkMesh()

	if region == nil {
		region = universe
	}
	host := m.Buffer().HostCopy()
	h := host.Vectors()
	n := m.Mesh().Size()

	for iz := 0; iz < n[Z]; iz++ {
		for iy := 0; iy < n[Y]; iy++ {
			for ix := 0; ix < n[X]; ix++ {
				r := Index2Coord(ix, iy, iz)
				x, y, z := r[X], r[Y], r[Z]
				if region(x, y, z) { // inside
					m := conf(x, y, z)
					h[X][iz][iy][ix] = float32(m[X])
					h[Y][iz][iy][ix] = float32(m[Y])
					h[Z][iz][iy][ix] = float32(m[Z])
				}
			}
		}
	}
	m.SetArray(host)
}

// set m to config in region
func (m *magnetization) SetRegion(region int, conf Config) {
	defRegionId(region)
	host := m.Buffer().HostCopy()
	h := host.Vectors()
	n := m.Mesh().Size()
	r := byte(region)

	regionsArr := regions.HostArray()

	for iz := 0; iz < n[Z]; iz++ {
		for iy := 0; iy < n[Y]; iy++ {
			for ix := 0; ix < n[X]; ix++ {
				pos := Index2Coord(ix, iy, iz)
				x, y, z := pos[X], pos[Y], pos[Z]
				if regionsArr[iz][iy][ix] == r {
					v := conf(x, y, z)
					if v == (data.Vector{}) && geometry.GetCell(ix, iy, iz) == 0 {
						continue
					}
					v = unitMagnetization(v)
					h[X][iz][iy][ix] = float32(v[X])
					h[Y][iz][iy][ix] = float32(v[Y])
					h[Z][iz][iy][ix] = float32(v[Z])
				}
			}
		}
	}
	m.SetArray(host)
}

// Sample at the physical centers of the new cells, extending the nearest
// edge value where the new window reaches beyond the old one.
func resampleMagnetization(src *data.Slice, oldCell [3]float64, mesh *data.Mesh) *data.Slice {
	oldSize, size, cell := src.Size(), mesh.Size(), mesh.CellSize()
	var from [3][]int
	for axis, n := range size {
		from[axis] = make([]int, n)
		for i := range n {
			x := (float64(i) - 0.5*float64(n-1)) * cell[axis]
			idx := maskIndex(x, oldCell[axis], oldSize[axis])
			from[axis][i] = max(0, min(idx, oldSize[axis]-1))
		}
	}
	dst := data.NewSlice(VECTOR, size)
	in, out := src.Host(), dst.Host()
	for z, oz := range from[Z] {
		for y, oy := range from[Y] {
			base, oldBase := (z*size[Y]+y)*size[X], (oz*oldSize[Y]+oy)*oldSize[X]
			for x, ox := range from[X] {
				for c := range VECTOR {
					out[c][base+x] = in[c][oldBase+ox]
				}
			}
		}
	}
	return dst
}

func (m *magnetization) resize(oldCell [3]float64) {
	backup := m.Buffer().HostCopy()
	s2 := Mesh().Size()
	resized := resampleMagnetization(backup, oldCell, Mesh())
	m.buffer_.Free()
	m.buffer_ = cuda.NewSlice(VECTOR, s2)
	data.Copy(m.buffer_, resized)
}
