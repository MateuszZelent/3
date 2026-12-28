// 3D Voronoi tessellation. Contributed by Peyton Murray.

package engine

import (
	"math"
	"math/rand"

	"github.com/mumax/3/util"
)

// Version 2 samples distinct cell centers and clamps the count to the mask size.
// Seeded maps differ from version 1, which sampled with replacement.
const grain3dAlgorithmVersion = 2

var GrainCutShape = false // complete all voronoi grains whose centre lies within the shape. Warning, this also cuts away parts of the shape whose closest voronoi centre lies outside the shape

func init() {
	DeclFunc("ext_make3dgrains", Voronoi3d, "3D Voronoi tesselation over shape (grain size, starting region number, num regions, shape, seed)")
	DeclROnly("ext_make3dgrainsVersion", grain3dAlgorithmVersion, "Version of the seeded 3D grain tessellation algorithm")
	DeclVar("ext_grainCutShape", &GrainCutShape, "Whether to add the complete (3D) voronoi grain, only if its centre lies within the shape (default=false)")
}

func Voronoi3d(grainsize float64, startRegion int, numRegions int, inputShape Shape, seed int) {
	Refer("Lel2014")
	SetBusy(true)
	defer SetBusy(false)

	t := newTesselation3d(grainsize, numRegions, int64(seed), startRegion, inputShape)
	regions.define(t.RegionOf)
}

type tesselation3d struct {
	grainsize   float64
	maxRegion   int
	rnd         *rand.Rand
	startRegion int
	shape       Shape      //Shape of the tesselated region
	cutShape    bool       // Capture the option when the tessellation is created.
	centers     []center3d //List of Voronoi centers
}

// Stores location of each Voronoi center
type center3d struct {
	x, y, z float64 // center position (m)
	region  byte    // region for all cells near center
}

// Stores location of each cell
type cellLocs struct{ x, y, z float64 }

// nRegion exclusive
func newTesselation3d(grainsize float64, nRegion int, seed int64, startRegion int, inputShape Shape) *tesselation3d {
	validateGrainParameters(grainsize, startRegion, nRegion)
	util.AssertMsg(inputShape != nil, "grain shape must be defined")
	t := tesselation3d{grainsize,
		nRegion,
		rand.New(rand.NewSource(seed)),
		startRegion,
		inputShape,
		GrainCutShape,
		make([]center3d, 0)}

	t.makeRandomCenters()
	return &t
}

func (t *tesselation3d) makeRandomCenters() {
	cells := t.tabulateCells()
	if len(cells) == 0 {
		return
	}

	// Grains are sampled from distinct cells. A nonempty mask has at least
	// one center, and an undersized grain cannot create more centers than cells.
	shapeVolume := cellVolume() * float64(len(cells))
	grainVolume := (math.Pi / 6) * t.grainsize * t.grainsize * t.grainsize
	nGrains := t.grainCenterCount(shapeVolume/grainVolume, len(cells))
	t.centers = t.sampleCenters(cells, nGrains)
}

func (t *tesselation3d) sampleCenters(cells []cellLocs, nGrains int) []center3d {
	indices := t.rnd.Perm(len(cells))
	centers := make([]center3d, nGrains)
	for i := range centers {
		c := cells[indices[i]]
		centers[i] = center3d{c.x, c.y, c.z, byte(t.startRegion + t.rnd.Intn(t.maxRegion))}
	}
	return centers
}

// Creates a slice of all cells which fall in the shape specified in the constructor.
func (t *tesselation3d) tabulateCells() []cellLocs {
	//Initialze array of cells
	cells := make([]cellLocs, 0)

	//Get the mesh size
	meshSize := MeshSize()

	//Iterate across all cells in the mesh, and append those that are inside the shape
	inside := false
	for ix := 0; ix < meshSize[0]; ix++ {
		for iy := 0; iy < meshSize[1]; iy++ {
			for iz := 0; iz < meshSize[2]; iz++ {

				cell := Index2Coord(ix, iy, iz)

				x := cell.X()
				y := cell.Y()
				z := cell.Z()

				inShape := t.shape(x, y, z)
				inside = inside || inShape
				if inShape || t.cutShape {
					cells = append(cells, cellLocs{x, y, z})
				}
			}
		}
	}

	print("Number of cells in region: ", len(cells), "\n")
	print("Number of cells in universe: ", meshSize[0]*meshSize[1]*meshSize[2], "\n")

	if !inside {
		return nil
	}
	return cells
}

func (t *tesselation3d) RegionOf(x, y, z float64) int {
	// Check if the point is within the shape or if we're cutting the shape along the grains
	if len(t.centers) == 0 || !(t.shape(x, y, z) || t.cutShape) {
		return -1 // Regions < 0 won't be rastered
	}

	// Find the nearest center point to the (x, y, z) position
	nearest := center3d{x, y, z, 0}
	mindist := math.Inf(1)
	for _, c := range t.centers {
		dist := sqr(x-c.x) + sqr(y-c.y) + sqr(z-c.z)
		if dist < mindist {
			nearest = c
			mindist = dist
		}
	}

	// Check if the nearest point's region should be returned
	if (t.shape(x, y, z) && !t.cutShape) || (t.shape(nearest.x, nearest.y, nearest.z) && t.cutShape) {
		return int(nearest.region)
	}

	return -1
}

// The normal approximation has mean and variance lambda. Clamp before
// converting to int, including when a very small grain size gives +Inf.
func (t *tesselation3d) grainCenterCount(lambda float64, cells int) int {
	if cells == 0 {
		return 0
	}
	if math.IsInf(lambda, 1) {
		return cells
	}
	n := lambda + math.Sqrt(lambda)*t.rnd.NormFloat64()
	if n >= float64(cells) {
		return cells
	}
	if !(n >= 0.5) {
		return 1
	}
	return max(1, int(n+0.5))
}
