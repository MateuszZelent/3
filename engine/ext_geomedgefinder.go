package engine

import (
	"strings"

	"github.com/mumax/3/cuda"
	"github.com/mumax/3/util"
)

func init() {
	DeclFunc("ext_GeomEdge", ext_GeomEdge, "Returns an edge (+x, -x, +y, -y, +z, -z) of the geometry as a Shape. The Shape may not update automatically after changes to the mesh or geometry; rerun the function to refresh.")
}

func ext_GeomEdge(axis string) Shape {

	s, r := geometry.Slice()
	if r {
		defer cuda.Recycle(s)
	}

	arr3d := s.HostCopy().Scalars()

	n := Mesh().Size()
	Nx, Ny, Nz := n[X], n[Y], n[Z]
	PBC := Mesh().PBC()

	edgemask := make([]bool, Nx*Ny*Nz)

	var offx, offy, offz int
	switch strings.ToLower(axis) {
	case "+x":
		offx, offy, offz = 1, 0, 0
	case "-x":
		offx, offy, offz = -1, 0, 0
	case "+y":
		offx, offy, offz = 0, 1, 0
	case "-y":
		offx, offy, offz = 0, -1, 0
	case "+z":
		offx, offy, offz = 0, 0, 1
	case "-z":
		offx, offy, offz = 0, 0, -1
	default:
		util.Log("GeometryEdge: invalid direction '" + axis + "'. Use +x, -x, +y, -y, +z, or -z")
	}

	for k := 0; k < Nz; k++ {
		for j := 0; j < Ny; j++ {
			for i := 0; i < Nx; i++ {

				if arr3d[k][j][i] == 0 {
					continue
				}

				nx, ny, nz := wrapPBC(i+offx, X), wrapPBC(j+offy, Y), wrapPBC(k+offz, Z)
				if nx < 0 || nx >= Nx || ny < 0 || ny >= Ny || nz < 0 || nz >= Nz || arr3d[nz][ny][nx] == 0 {
					edgemask[(k*Ny+j)*Nx+i] = true
				}
			}
		}
	}

	// Any nonzero repetition count enables periodicity in that direction.
	period := Mesh().WorldSize()
	for axis, repetitions := range PBC {
		if repetitions == 0 {
			period[axis] = 0
		}
	}
	return maskToShape(edgemask).Repeat(period[X], period[Y], period[Z]).Transl(-TotalShift, -TotalYShift, 0)
}

// Helper function to wrap bool mask into a Shape
func maskToShape(mask []bool) Shape {
	n := Mesh().Size()
	Nx, Ny, Nz := n[X], n[Y], n[Z]
	d := Mesh().CellSize()

	return func(x, y, z float64) bool {
		ix := maskIndex(x, d[X], Nx)
		iy := maskIndex(y, d[Y], Ny)
		iz := maskIndex(z, d[Z], Nz)

		if ix < 0 || ix >= Nx || iy < 0 || iy >= Ny || iz < 0 || iz >= Nz {
			return false
		}
		return mask[(iz*Ny+iy)*Nx+ix]
	}
}
