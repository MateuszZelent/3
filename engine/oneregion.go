package engine

import (
	"fmt"

	"github.com/mumax/3/cuda"
	"github.com/mumax/3/data"
	"github.com/mumax/3/util"
)

func sInRegion(q Quantity, r int) ScalarField {
	return AsScalarField(inRegion(q, r))
}

func vInRegion(q Quantity, r int) VectorField {
	return AsVectorField(inRegion(q, r))
}

func sOneRegion(q Quantity, r int) *sOneReg {
	util.Argument(q.NComp() == 1)
	return &sOneReg{*newOneRegion(q, r)}
}

func vOneRegion(q Quantity, r int) *vOneReg {
	util.Argument(q.NComp() == 3)
	return &vOneReg{*newOneRegion(q, r)}
}

type sOneReg struct{ oneReg }

func (q *sOneReg) Average() float64 { return q.average()[0] }

// AverageBox averages over all cells of the region, including nonmagnetic cells.
func (q *sOneReg) AverageBox() float64 { return q.boxAverage()[0] }

type vOneReg struct{ oneReg }

func (q *vOneReg) Average() data.Vector { return unslice(q.average()) }

// AverageBox averages over all cells of the region, including nonmagnetic cells.
func (q *vOneReg) AverageBox() data.Vector { return unslice(q.boxAverage()) }

// represents a new quantity equal to q in the given region, 0 outside.
type oneReg struct {
	parent Quantity
	region int
}

func inRegion(q Quantity, region int) Quantity {
	return newOneRegion(q, region)
}

func newOneRegion(q Quantity, region int) *oneReg {
	util.Argument(0 <= region && region < NREGION)
	return &oneReg{q, region}
}

func (q *oneReg) NComp() int             { return q.parent.NComp() }
func (q *oneReg) Name() string           { return fmt.Sprint(NameOf(q.parent), ".region", q.region) }
func (q *oneReg) Unit() string           { return UnitOf(q.parent) }
func (q *oneReg) Mesh() *data.Mesh       { return MeshOf(q.parent) }
func (q *oneReg) EvalTo(dst *data.Slice) { EvalTo(q, dst) }

// returns a new slice equal to q in the given region, 0 outside.
func (q *oneReg) Slice() (*data.Slice, bool) {
	src := ValueOf(q.parent)
	defer cuda.Recycle(src)
	out := cuda.Buffer(q.NComp(), q.Mesh().Size())
	cuda.RegionSelect(out, src, regions.Gpu(), byte(q.region))
	return out, true
}

func (q *oneReg) average() []float64 {
	// Reduced magnetization is a value per magnetic volume. Its components
	// must use the same weighting as m.Average(). Other quantities retain
	// their region-of-the-box averages.
	if isMagnetizationQuantity(q.parent) {
		return q.magnetAverage()
	}
	return q.boxAverage()
}

func isMagnetizationQuantity(q Quantity) bool {
	switch p := q.(type) {
	case *magnetization:
		return true
	case *component:
		return isMagnetizationQuantity(p.parent)
	}
	return false
}

// magnetAverage averages this region over its magnetic volume. It is also
// useful for fields whose values should be projected only inside the magnet.
func (q *oneReg) magnetAverage() []float64 {
	slice, r := q.Slice()
	if r {
		defer cuda.Recycle(slice)
	}
	return sAverageMagnetRegion(slice, q.region)
}

// boxAverage includes all cells in the region. An empty region averages to zero.
func (q *oneReg) boxAverage() []float64 {
	volume := regions.volume(q.region)
	if volume == 0 {
		return make([]float64, q.NComp())
	}
	slice, r := q.Slice()
	if r {
		defer cuda.Recycle(slice)
	}
	avg := sAverageUniverse(slice)
	sDiv(avg, volume)
	return avg
}

func boxAverageOf(q Quantity) []float64 {
	if region, ok := q.(*oneReg); ok {
		return region.boxAverage()
	}
	return qAverageUniverse(q)
}

func magnetAverageOf(q Quantity) []float64 {
	if region, ok := q.(*oneReg); ok {
		return region.magnetAverage()
	}
	s := ValueOf(q)
	defer cuda.Recycle(s)
	return sAverageMagnet(s)
}

func (q *oneReg) Average() []float64 { return q.average() }

// slice division
func sDiv(v []float64, x float64) {
	for i := range v {
		v[i] /= x
	}
}
