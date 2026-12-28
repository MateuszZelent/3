package engine

import (
	"math"
	"math/rand"
	"testing"

	"github.com/mumax/3/data"
)

func TestGrainParametersRejectInvalidInputs(t *testing.T) {
	for _, tc := range []struct {
		name       string
		size       float64
		start, num int
	}{
		{"zero size", 0, 0, 1},
		{"negative size", -1, 0, 1},
		{"infinite size", math.Inf(1), 0, 1},
		{"nan size", math.NaN(), 0, 1},
		{"negative start", 1, -1, 1},
		{"empty range", 1, 0, 0},
		{"overflow range", 1, 250, 7},
		{"out of bounds start", 1, 256, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if _, ok := recover().(UserErr); !ok {
					t.Fatal("expected invalid grain parameters to panic")
				}
			}()
			validateGrainParameters(tc.size, tc.start, tc.num)
		})
	}
	validateGrainParameters(1, 255, 1)
	validateGrainParameters(1, 0, 256)
}

func TestGrainBoundaryRejectsInvalidRanges(t *testing.T) {
	for _, tc := range []struct {
		name               string
		start, num, offset int
		thickness          float64
		flag               int
	}{
		{"count overflow", 250, 7, 0, 0, 1},
		{"offset overflow", 250, 6, 1, 0, 1},
		{"offset underflow", 1, 1, -2, 0, 1},
		{"zero count", 0, 0, 0, 0, 1},
		{"negative thickness", 1, 1, 0, -1, 1},
		{"nonfinite thickness", 1, 1, 0, math.NaN(), 1},
		{"invalid zero flag", 1, 1, 0, 0, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if _, ok := recover().(UserErr); !ok {
					t.Fatal("expected invalid boundary parameters to panic")
				}
			}()
			ext_grainboundaries(tc.start, tc.num, tc.offset, tc.thickness, tc.flag)
		})
	}
}

func TestGrainCentersAreDistinctAndReproducible(t *testing.T) {
	cells := make([]cellLocs, 128)
	for i := range cells {
		cells[i] = cellLocs{x: float64(i)}
	}
	sample := func() []center3d {
		v := tesselation3d{rnd: rand.New(rand.NewSource(3)), startRegion: 5, maxRegion: 3}
		return v.sampleCenters(cells, len(cells))
	}
	first, second := sample(), sample()
	seen := make(map[float64]bool)
	for i, c := range first {
		if c != second[i] {
			t.Fatalf("seed changed center %d", i)
		}
		if seen[c.x] || c.x < 0 || c.x >= float64(len(cells)) || c.region < 5 || c.region > 7 {
			t.Fatalf("invalid or duplicate center %+v", c)
		}
		seen[c.x] = true
	}
	if len(seen) != len(cells) {
		t.Fatalf("sampled %d distinct cells, want %d", len(seen), len(cells))
	}
}

func TestGrainCenterCountForSmallAndLargeMasks(t *testing.T) {
	for seed := int64(0); seed < 100; seed++ {
		v := tesselation3d{rnd: rand.New(rand.NewSource(seed))}
		if n := v.grainCenterCount(0, 0); n != 0 {
			t.Fatalf("empty mask produced %d centers", n)
		}
		if n := v.grainCenterCount(0.001, 4); n < 1 || n > 4 {
			t.Fatalf("nonempty mask produced %d centers", n)
		}
		if n := v.grainCenterCount(math.Inf(1), 4); n != 4 {
			t.Fatalf("oversized sample produced %d centers, want 4", n)
		}
	}
}

func TestGrainRegionOfRespectsCapturedShapeAndCutMode(t *testing.T) {
	shape := func(x, y, z float64) bool { return x >= 0 }
	v := tesselation3d{shape: shape, centers: []center3d{{x: 1, region: 5}, {x: -1, region: 6}}}
	if got := v.RegionOf(-1, 0, 0); got != -1 {
		t.Fatalf("uncut shape outside = %d, want -1", got)
	}
	if got := v.RegionOf(1, 0, 0); got != 5 {
		t.Fatalf("uncut shape inside = %d, want 5", got)
	}
	v.cutShape = true
	if got := v.RegionOf(-1, 0, 0); got != -1 {
		t.Fatalf("grain centered outside shape = %d, want -1", got)
	}
	if got := v.RegionOf(0.1, 0, 0); got != 5 {
		t.Fatalf("grain centered inside shape = %d, want 5", got)
	}
	v.centers = nil
	if got := v.RegionOf(1, 0, 0); got != -1 {
		t.Fatalf("empty tessellation = %d, want -1", got)
	}
}

func TestGrain3dShapeEdgeSeedAndEmptyMask(t *testing.T) {
	oldMesh, oldCut, oldX, oldY := globalmesh_, GrainCutShape, TotalShift, TotalYShift
	defer func() { globalmesh_, GrainCutShape, TotalShift, TotalYShift = oldMesh, oldCut, oldX, oldY }()
	globalmesh_ = *data.NewMesh(32, 32, 32, 1e-9, 1e-9, 1e-9)
	TotalShift, TotalYShift = 0, 0
	GrainCutShape = true
	v := newTesselation3d(8e-9, 250, 238948790, 2, Ellipsoid(16e-9, 16e-9, 16e-9))
	for _, tc := range []struct {
		ijk  [3]int
		want int
	}{
		{[3]int{15, 15, 15}, 159},
		{[3]int{8, 15, 15}, -1},
		{[3]int{17, 8, 13}, 97},
	} {
		r := Index2Coord(tc.ijk[0], tc.ijk[1], tc.ijk[2])
		if got := v.RegionOf(r[X], r[Y], r[Z]); got != tc.want {
			t.Errorf("cell %v: got %d, want %d", tc.ijk, got, tc.want)
		}
	}
	for _, cut := range []bool{false, true} {
		GrainCutShape = cut
		empty := newTesselation3d(1e-9, 1, 0, 5, func(x, y, z float64) bool { return false })
		if len(empty.centers) != 0 || empty.RegionOf(0, 0, 0) != -1 {
			t.Errorf("cut=%t: empty mask created grains", cut)
		}
	}
}
