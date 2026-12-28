package engine

import (
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"

	"github.com/mumax/3/data"
	"github.com/mumax/3/httpfs"
	"github.com/mumax/3/util"
)

func init() {
	DeclFunc("Ellipsoid", Ellipsoid, "3D Ellipsoid with axes in meter")
	DeclFunc("Superball", Superball, "3D Superball with diameter in meter and shape parameter p."+
		"<br>Interpolates between a cube (p=+∞), sphere (p=1), octahedron (p=0.5) and empty space (p≤0).")
	DeclFunc("Ellipse", Ellipse, "2D Ellipse with axes in meter")
	DeclFunc("Cone", Cone, "3D Cone with diameter and height in meter. The base is at z=0."+
		"<br>If the height is positive, the tip points in the +z direction.")
	DeclFunc("Cylinder", Cylinder, "3D Cylinder with diameter and height in meter")
	DeclFunc("Circle", Circle, "2D Circle with diameter in meter")
	DeclFunc("Wave", Wave, "Infinite cosine-edged waveguide with period and minimum/maximum width in meter")
	DeclFunc("SinWaveguide", SinWaveguide, "Finite sinusoidal waveguide along x with arguments length, width, height, period and centerline amplitude")
	DeclFunc("SinWaveguide2", SinWaveguide2, "Finite sinusoidal waveguide along x with arguments length, width, height, period, centerline amplitude, phase and z offset")
	DeclFunc("ArchWaveguide", ArchWaveguide, "Finite half-sine arch waveguide along x with arguments length, width, height, arch height and z offset")
	DeclFunc("Cuboid", Cuboid, "Cuboid with sides in meter")
	DeclFunc("Rect", Rect, "2D rectangle with size in meter")
	DeclFunc("Square", Square, "2D square with size in meter")
	DeclFunc("Triangle", Triangle, "2D triangle with vertices (x0, y0), (x1, y1) and (x2, y2)")
	DeclFunc("EqTriangle", EqTriangle, "2D equilateral triangle centered at the origin")
	DeclFunc("RTriangle", RTriangle, "2D equilateral triangle clipped by a circle")
	DeclFunc("Hexagon", Hexagon, "2D regular hexagon centered at the origin")
	DeclFunc("Diamond", Diamond, "2D diamond with x and y diagonals in meter")
	DeclFunc("Squircle", Squircle, "3D rounded rectangle with x/y side lengths, thickness and squareness parameter")
	DeclFunc("Line", Line, "3D line segment between (x1, y1, z1) and (x2, y2, z2), with given diameter, in meter."+
		"<br>Last element specifies the line cap, which can be 'infinite', 'round' or 'flat'."+
		"<br>Using zero diameter creates a minimally connected geometry, unless it is later scaled/rotated.")
	DeclFunc("Line2D", Line2D, "2D equivalent of Line(), resulting in a uniform fill along the z-axis")
	DeclFunc("XRange", XRange, "Part of space between x1 (inclusive) and x2 (exclusive), in meter")
	DeclFunc("YRange", YRange, "Part of space between y1 (inclusive) and y2 (exclusive), in meter")
	DeclFunc("ZRange", ZRange, "Part of space between z1 (inclusive) and z2 (exclusive), in meter")
	DeclFunc("Layers", Layers, "Part of space between cell layer1 (inclusive) and layer2 (exclusive), in integer indices. Note: based on the current cell size, so may no longer be valid if cell size is changed.")
	DeclFunc("Layer", Layer, "Single layer (along z), by integer index starting from 0. Note: based on the current cell size, so may no longer be valid if cell size is changed.")
	DeclFunc("Universe", Universe, "Entire space")
	DeclFunc("Cell", Cell, "Single cell with given integer index (i, j, k)")
	DeclFunc("ImageShape", ImageShape, "Use dark pixels of a black/white image as shape, with transparency composited on white")
	DeclFunc("VoxelShape", VoxelShape, "Use slice (ScalarMask containing 0s and 1s) of rectangular cells (with size defined by last 3 arguments) as a 3D object")
	DeclFunc("GrainRoughness", GrainRoughness, "Grainy surface with different heights per grain "+
		"with a typical grain size (first argument), minimal height (second argument), and maximal "+
		"height (third argument). The last argument is a seed for the random number generator.")
}

// geometrical shape for setting sample geometry
type Shape func(x, y, z float64) bool

// Ellipsoid with given diameters
func Ellipsoid(diamx, diamy, diamz float64) Shape {
	return func(x, y, z float64) bool {
		return sqr64(x/diamx)+sqr64(y/diamy)+sqr64(z/diamz) <= 0.25
	}
}

// Superball with given diameter and shape parameter p
// A superball is defined by the inequality:
//
//	|x/r|^(2p) + |y/r|^(2p) + |z/r|^(2p) ≤ 1
//
// where r is the radius and p controls the shape:
//   - p > 1 gives a rounded cube
//   - p = 1 gives a sphere
//   - p = 0.5 gives an octahedron
//   - p <= 0 gives empty space
//
// for consistency with other shapes, diameter (2r) is used as parameter instead of radius
func Superball(diameter, p float64) Shape {
	if p <= 0 { // Yields empty shape
		return func(x, y, z float64) bool { return false }
	}
	return func(x, y, z float64) bool {
		norm := math.Pow(math.Abs(2*x/diameter), 2*p) +
			math.Pow(math.Abs(2*y/diameter), 2*p) +
			math.Pow(math.Abs(2*z/diameter), 2*p)
		return norm <= 1
	}
}

func Ellipse(diamx, diamy float64) Shape {
	return Ellipsoid(diamx, diamy, math.Inf(1))
}

// 3D Cone with base at z=0 and vertex at z=height.
func Cone(diam, height float64) Shape {
	return func(x, y, z float64) bool {
		return (height-z)*z >= 0 && sqr64(x/diam)+sqr64(y/diam) <= 0.25*sqr64(1-z/height)
	}
}

func Circle(diam float64) Shape {
	return Cylinder(diam, math.Inf(1))
}

// Wave creates an infinitely long waveguide whose width varies periodically
// along x. This retains the geometry and parameter convention used by Amumax.
func Wave(period, minWidth, maxWidth float64) Shape {
	if period <= 0 || minWidth <= 0 || maxWidth < minWidth {
		panic(UserErr("Wave: require period > 0 and 0 < minWidth <= maxWidth"))
	}
	return func(x, y, z float64) bool {
		edge := (math.Cos(x/period*2*math.Pi)/2 - 0.5) * (maxWidth - minWidth) / 2
		return y > edge-minWidth/2 && y < -edge+minWidth/2
	}
}

// SinWaveguide creates a finite strip along x whose centerline oscillates in z.
func SinWaveguide(length, width, height, period, amplitude float64) Shape {
	return SinWaveguide2(length, width, height, period, amplitude, 0, 0)
}

// SinWaveguide2 is SinWaveguide with explicit phase and vertical offset.
func SinWaveguide2(length, width, height, period, amplitude, phase, z0 float64) Shape {
	validateWaveguideDimensions("SinWaveguide2", length, width, height, period)
	halfLength, halfWidth, halfHeight := length/2, width/2, height/2
	k := 2 * math.Pi / period
	return func(x, y, z float64) bool {
		if x < -halfLength || x > halfLength || y < -halfWidth || y > halfWidth {
			return false
		}
		center := z0 + amplitude*math.Sin(k*x+phase)
		return z >= center-halfHeight && z < center+halfHeight
	}
}

// ArchWaveguide creates a single half-sine arch with both ends at z0.
func ArchWaveguide(length, width, height, archHeight, z0 float64) Shape {
	validateWaveguideDimensions("ArchWaveguide", length, width, height, length)
	halfLength, halfWidth, halfHeight := length/2, width/2, height/2
	return func(x, y, z float64) bool {
		if x < -halfLength || x > halfLength || y < -halfWidth || y > halfWidth {
			return false
		}
		t := (x + halfLength) / length
		center := z0 + archHeight*math.Sin(math.Pi*t)
		return z >= center-halfHeight && z < center+halfHeight
	}
}

func validateWaveguideDimensions(name string, length, width, height, period float64) {
	if length <= 0 || width <= 0 || height <= 0 || period <= 0 {
		panic(UserErr(name + ": length, width, height and period must be positive"))
	}
}

// cylinder along z.
func Cylinder(diam, height float64) Shape {
	return func(x, y, z float64) bool {
		return z <= height/2 && z >= -height/2 &&
			sqr64(x/diam)+sqr64(y/diam) <= 0.25
	}
}

// 3D Rectangular slab with given sides.
func Cuboid(sidex, sidey, sidez float64) Shape {
	return func(x, y, z float64) bool {
		rx, ry, rz := sidex/2, sidey/2, sidez/2
		return x < rx && x > -rx && y < ry && y > -ry && z < rz && z > -rz
	}
}

// 2D Rectangle with given sides.
func Rect(sidex, sidey float64) Shape {
	return func(x, y, z float64) bool {
		rx, ry := sidex/2, sidey/2
		return x < rx && x > -rx && y < ry && y > -ry
	}
}

// 2D square with given side.
func Square(side float64) Shape {
	return Rect(side, side)
}

// 2D triangle with given vertices.
func Triangle(x0, y0, x1, y1, x2, y2 float64) Shape {
	denom := x0*(y1-y2) + x1*(y2-y0) + x2*(y0-y1) // 2 * area
	if denom == 0 {
		return func(x, y, z float64) bool { return false }
	}
	A2m1 := 1 / denom

	Sc := A2m1 * (y0*x2 - x0*y2)
	Sx := A2m1 * (y2 - y0)
	Sy := A2m1 * (x0 - x2)

	Tc := A2m1 * (x0*y1 - y0*x1)
	Tx := A2m1 * (y0 - y1)
	Ty := A2m1 * (x1 - x0)

	return func(x, y, z float64) bool {
		// barycentric coordinates
		s := Sc + Sx*x + Sy*y
		t := Tc + Tx*x + Ty*y
		return ((0 <= s) && (0 <= t) && (s+t <= 1))
	}
}

// EqTriangle creates an equilateral triangle centered at the origin.
func EqTriangle(side float64) Shape {
	if side <= 0 {
		panic(UserErr("EqTriangle: side must be positive"))
	}
	c := math.Sqrt(3)
	return func(x, y, z float64) bool {
		return y > -side/(2*c) && y < x*c+side/c && y < -x*c+side/c
	}
}

// RTriangle is an equilateral triangle clipped by a circle of diameter diam.
func RTriangle(side, diam float64) Shape {
	triangle := EqTriangle(side)
	if diam <= 0 {
		panic(UserErr("RTriangle: diameter must be positive"))
	}
	radius2 := diam * diam / 4
	return func(x, y, z float64) bool {
		return triangle(x, y, z) && x*x+y*y < radius2
	}
}

func Hexagon(side float64) Shape {
	if side <= 0 {
		panic(UserErr("Hexagon: side must be positive"))
	}
	a, b := math.Sqrt(3), math.Sqrt(3)*side
	return func(x, y, z float64) bool {
		return y < b/2 && y < -a*x+b && y > a*x-b && y > -b/2 && y > -a*x-b && y < a*x+b
	}
}

func Diamond(sideX, sideY float64) Shape {
	if sideX <= 0 || sideY <= 0 {
		panic(UserErr("Diamond: both diagonals must be positive"))
	}
	a, b := sideY/sideX, sideY/2
	return func(x, y, z float64) bool {
		return y < a*x+b && y < -a*x+b && y > a*x-b && y > -a*x-b
	}
}

// Squircle creates a rounded rectangular prism. Parameter a controls the
// transition from ellipse (a=0) to rectangle (a=1).
func Squircle(sideX, sideY, sideZ, a float64) Shape {
	if sideX <= 0 || sideY <= 0 || sideZ <= 0 || a < 0 || a > 1 {
		panic(UserErr("Squircle: sides must be positive and a must be in [0, 1]"))
	}
	rx, ry, rz := sideX/2, sideY/2, sideZ/2
	return func(x, y, z float64) bool {
		// The quartic also admits disconnected branches outside the box.
		if math.Abs(x) > rx || math.Abs(y) > ry || math.Abs(z) > rz {
			return false
		}
		nx, ny := x/rx, y/ry
		return a == 1 || nx*nx+ny*ny-a*nx*nx*ny*ny <= 1
	}
}

// Line segment from (x1, y1) to (x2, y2).
// Line capping modes are
//   - "infinite": line extends indefinitely beyond the two specified points.
//   - "round": the line segment ends in circles at the two specified points.
//   - "flat": the line segment ends in a flat plane at the two specified points.
func Line2D(x1, y1, x2, y2, diam float64, linecap string) Shape {
	if diam == 0 { // Special case: shape consists of all cells that line intersects
		return LineIntersectsCell([3]float64{x1, y1, 0}, [3]float64{x2, y2, 0}, 2, linecap)
	}

	a, b := x2-x1, y2-y1
	lenSq := a*a + b*b
	switch linecap {
	case "infinite":
		return func(x, y, z float64) bool {
			return diam*diam/4 >= math.Pow((x-x1)*(y-y2)-(x-x2)*(y-y1), 2)/lenSq
		}
	case "round", "flat":
		return func(x, y, z float64) bool {
			param := -1.0
			if lenSq != 0 {
				param = ((x-x1)*a + (y-y1)*b) / lenSq
			}

			if linecap == "flat" && (param < 0 || param > 1) { // If param is not in [0,1], then point is beyond line segment
				return false
			}

			xx, yy := 0., 0.
			if param < 0 {
				xx, yy = x1, y1
			} else if param > 1 {
				xx, yy = x2, y2
			} else {
				xx, yy = x1+param*a, y1+param*b
			}
			dx, dy := x-xx, y-yy
			return math.Sqrt(dx*dx+dy*dy) <= diam/2
		}
	default:
		util.Fatal("Line capping method \"" + linecap + "\" is not implemented")
		return nil
	}
}

// Same as Line2D but in 3D
func Line(x1, y1, z1, x2, y2, z2, diam float64, linecap string) Shape {
	if diam == 0 { // Special case: shape consists of all cells that line intersects
		return LineIntersectsCell([3]float64{x1, y1, z1}, [3]float64{x2, y2, z2}, 3, linecap)
	}

	a, b, c := x2-x1, y2-y1, z2-z1
	lenSq := a*a + b*b + c*c
	switch linecap {
	case "infinite":
		return func(x, y, z float64) bool {
			dx1, dy1, dz1 := x-x1, y-y1, z-z1
			dx2, dy2, dz2 := x-x2, y-y2, z-z2
			cross1, cross2, cross3 := dy1*dz2-dy2*dz1, dx1*dz2-dx2*dz1, dx1*dy2-dx2*dy1
			return diam*diam/4 >= (cross1*cross1+cross2*cross2+cross3*cross3)/lenSq
		}
	case "round", "flat":
		return func(x, y, z float64) bool {
			param := -1.0
			if lenSq != 0 {
				param = ((x-x1)*a + (y-y1)*b + (z-z1)*c) / lenSq
			}

			if linecap == "flat" && (param < 0 || param > 1) { // If param is not in [0,1], then point is beyond line segment
				return false
			}

			xx, yy, zz := 0., 0., 0.
			if param < 0 {
				xx, yy, zz = x1, y1, z1
			} else if param > 1 {
				xx, yy, zz = x2, y2, z2
			} else {
				xx, yy, zz = x1+param*a, y1+param*b, z1+param*c
			}
			dx, dy, dz := x-xx, y-yy, z-zz
			return math.Sqrt(dx*dx+dy*dy+dz*dz) <= diam/2
		}
	default:
		util.Fatal("Line capping method \"" + linecap + "\" is not implemented")
		return nil
	}
}

func LineIntersectsCell(p1, p2 [3]float64, Ndim int, linecap string) Shape {
	eps := 1e-6
	return func(x, y, z float64) bool {
		p := [3]float64{x, y, z}
		tmin, tmax := math.Inf(-1), math.Inf(1)
		for c := range Ndim { // Iterate over axes
			cs := Mesh().CellSize()[c]
			axmin, axmax := p[c]-cs/2, p[c]+cs/2
			dax := p2[c] - p1[c]

			if math.Abs(dax) < eps*cs { // If along an axis: use faster check
				if p1[c] < axmin || p1[c] > axmax {
					return false
				}
			} else {
				t1 := (axmin - p1[c]) / dax
				t2 := (axmax - p1[c]) / dax
				if t1 > t2 {
					t1, t2 = t2, t1
				}
				tmin = math.Max(tmin, t1)
				tmax = math.Min(tmax, t2)
				if tmax < tmin-1e-15 {
					return false
				}
			}

			switch linecap {
			case "infinite":
				continue
			default: // Check if past line segment
				if math.Max(p1[c], p2[c]) < axmin || math.Min(p1[c], p2[c]) > axmax {
					return false
				}
			}
		}
		return true // If we survived all axes, then the t-intervals overlap, so an intersection exists.
	}
}

// All cells with x-coordinate between a and b
func XRange(a, b float64) Shape {
	return func(x, y, z float64) bool {
		return x >= a && x < b
	}
}

// All cells with y-coordinate between a and b
func YRange(a, b float64) Shape {
	return func(x, y, z float64) bool {
		return y >= a && y < b
	}
}

// All cells with z-coordinate between a and b
func ZRange(a, b float64) Shape {
	return func(x, y, z float64) bool {
		return z >= a && z < b
	}
}

// Cell layers #a (inclusive) up to #b (exclusive).
func Layers(a, b int) Shape {
	Nz := Mesh().Size()[Z]
	if a < 0 || a > Nz || b < 0 || b < a {
		util.Fatal("layers ", a, ":", b, " out of bounds (0 - ", Nz, ")")
	}
	c := Mesh().CellSize()[Z]
	z1 := Index2Coord(0, 0, a)[Z] - c/2
	z2 := Index2Coord(0, 0, b)[Z] - c/2
	return ZRange(z1, z2)
}

func Layer(index int) Shape {
	return Layers(index, index+1)
}

// Single cell with given index
func Cell(ix, iy, iz int) Shape {
	c := Mesh().CellSize()
	pos := Index2Coord(ix, iy, iz)
	x1 := pos[X] - c[X]/2
	y1 := pos[Y] - c[Y]/2
	z1 := pos[Z] - c[Z]/2
	x2 := pos[X] + c[X]/2
	y2 := pos[Y] + c[Y]/2
	z2 := pos[Z] + c[Z]/2
	return func(x, y, z float64) bool {
		return x > x1 && x < x2 &&
			y > y1 && y < y2 &&
			z > z1 && z < z2
	}
}

func Universe() Shape {
	return universe
}

// The entire space.
func universe(x, y, z float64) bool {
	return true
}

func ImageShape(fname string) Shape {
	r, err1 := httpfs.Open(fname)
	CheckRecoverable(err1)
	defer r.Close()
	img, _, err2 := image.Decode(r)
	CheckRecoverable(err2)

	return imageMask(img, Mesh().WorldSize())
}

func imageMask(img image.Image, world [3]float64) Shape {
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()

	// decode image into bool matrix for fast pixel lookup
	inside := make([][]bool, height)
	for iy := range inside {
		inside[iy] = make([]bool, width)
	}
	for iy := 0; iy < height; iy++ {
		for ix := 0; ix < width; ix++ {
			// RGBA returns alpha-premultiplied components.
			r, g, b, a := img.At(bounds.Min.X+ix, bounds.Max.Y-1-iy).RGBA()
			inside[iy][ix] = r+g+b+3*(0xffff-a) < (0xffff*3)/2
		}
	}

	// stretch the image onto the gridsize
	dx, dy := world[X]/float64(width), world[Y]/float64(height)
	return func(x, y, z float64) bool {
		ix := maskIndex(x, dx, width)
		iy := maskIndex(y, dy, height)
		if ix < 0 || ix >= width || iy < 0 || iy >= height {
			return false
		} else {
			return inside[iy][ix]
		}
	}
}

// Cells use half-open intervals. Truncation would map (-1, 0) to pixel 0.
func maskIndex(coord, step float64, count int) int {
	return int(math.Floor(coord/step + 0.5*float64(count)))
}

func VoxelShape(voxels *data.Slice, a, b, c float64) Shape {
	if !(a > 0 && b > 0 && c > 0) || math.IsInf(a, 0) || math.IsInf(b, 0) || math.IsInf(c, 0) {
		panic(UserErr("VoxelShape: voxel sizes must be finite and positive"))
	}
	//component dimension check, expect 1D points
	if voxels.NComp() != 1 {
		util.Fatal("Voxel array fed has a wrong value dimension: ", voxels.NComp(), ", Aborting!")
	}

	//cut FP array into bool array
	arrSize := voxels.Size()
	voxelArr := make([]bool, arrSize[0]*arrSize[1]*arrSize[2])
	for ix := 0; ix < arrSize[0]; ix++ {
		for iy := 0; iy < arrSize[1]; iy++ {
			for iz := 0; iz < arrSize[2]; iz++ {
				voxelArr[iz*arrSize[0]*arrSize[1]+iy*arrSize[0]+ix] = voxels.Get(0, ix, iy, iz) > 0.5
			}
		}
	}

	//the predicate
	voxelSize := [3]float64{a, b, c}
	return func(x, y, z float64) bool {
		var ind [3]int
		coord := [3]float64{x, y, z}
		for c := 0; c < 3; c++ {
			ind[c] = maskIndex(coord[c], voxelSize[c], arrSize[c])
			if ind[c] < 0 || ind[c] >= arrSize[c] {
				//there is no geometry outside of the imported array
				return false
			}
		}

		//if not fallen through check against the previous array
		return voxelArr[ind[2]*arrSize[0]*arrSize[1]+ind[1]*arrSize[0]+ind[0]]
	}
}

func GrainRoughness(grainsize, zmin, zmax float64, seed int) Shape {
	t := newTesselation(grainsize, 256, int64(seed))
	return func(x, y, z float64) bool {
		if z <= zmin {
			return true
		}
		if z >= zmax {
			return false
		}
		r := t.RegionOf(x, y, z)
		return (z-zmin)/(zmax-zmin) < (float64(r) / 256)
	}
}

// Transl returns a translated copy of the shape.
func (s Shape) Transl(dx, dy, dz float64) Shape {
	return func(x, y, z float64) bool {
		return s(x-dx, y-dy, z-dz)
	}
}

// Infinitely repeats the shape with given period in x, y, z.
// A period of 0 or infinity means no repetition.
func (s Shape) Repeat(periodX, periodY, periodZ float64) Shape {
	return func(x, y, z float64) bool {
		return s(fmod(x, periodX), fmod(y, periodY), fmod(z, periodZ))
	}
}

func fmod(a, b float64) float64 {
	// Use [-b/2, b/2) for every copy, including the two seams of the
	// central copy. A mask's positive face is outside its source grid.
	b = math.Abs(b)
	if b == 0 || math.IsInf(b, 1) || (a >= -b/2 && a < b/2) {
		return a
	}
	r := math.Mod(a, b)
	if r >= b/2 {
		return r - b
	}
	if r < -b/2 {
		return r + b
	}
	return r
}

// Scale returns a scaled copy of the shape.
func (s Shape) Scale(sx, sy, sz float64) Shape {
	return func(x, y, z float64) bool {
		return s(x/sx, y/sy, z/sz)
	}
}

// Rotates the shape around the Z-axis, over θ radians.
func (s Shape) RotZ(θ float64) Shape {
	cos := math.Cos(θ)
	sin := math.Sin(θ)
	return func(x, y, z float64) bool {
		x_ := x*cos + y*sin
		y_ := -x*sin + y*cos
		return s(x_, y_, z)
	}
}

// Rotates the shape around the Y-axis, over θ radians.
func (s Shape) RotY(θ float64) Shape {
	cos := math.Cos(θ)
	sin := math.Sin(θ)
	return func(x, y, z float64) bool {
		x_ := x*cos - z*sin
		z_ := x*sin + z*cos
		return s(x_, y, z_)
	}
}

// Rotates the shape around the X-axis, over θ radians.
func (s Shape) RotX(θ float64) Shape {
	cos := math.Cos(θ)
	sin := math.Sin(θ)
	return func(x, y, z float64) bool {
		y_ := y*cos + z*sin
		z_ := -y*sin + z*cos
		return s(x, y_, z_)
	}
}

// Union of shapes a and b (logical OR).
func (a Shape) Add(b Shape) Shape {
	return func(x, y, z float64) bool {
		return a(x, y, z) || b(x, y, z)
	}
}

// Intersection of shapes a and b (logical AND).
func (a Shape) Intersect(b Shape) Shape {
	return func(x, y, z float64) bool {
		return a(x, y, z) && b(x, y, z)
	}
}

// Inverse (outside) of shape (logical NOT).
func (s Shape) Inverse() Shape {
	return func(x, y, z float64) bool {
		return !s(x, y, z)
	}
}

// Removes b from a (logical a AND NOT b)
func (a Shape) Sub(b Shape) Shape {
	return func(x, y, z float64) bool {
		return a(x, y, z) && !b(x, y, z)
	}
}

// Logical XOR of shapes a and b
func (a Shape) Xor(b Shape) Shape {
	return func(x, y, z float64) bool {
		A, B := a(x, y, z), b(x, y, z)
		return (A || B) && !(A && B)
	}
}

func sqr64(x float64) float64 { return x * x }
