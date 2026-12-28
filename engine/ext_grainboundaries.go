package engine

import (
	"math"

	"github.com/mumax/3/util"
)

var (
	ext_grainboundary_edgeX bool = true
	ext_grainboundary_edgeY bool = true
	ext_grainboundary_edgeZ bool = false
)

func init() {
	DeclFunc("ext_grainboundaries", ext_grainboundaries, "(startregion, numgrains, offset, boundarythickness, zeroflag). Given existing regions, reassigns boundaries for numgrains consecutive regions starting at startregion to region + offset. Boundary thickness is measured in metres. Zeroflag: 1 = region0 is normal, 0 = region0 acts as edge but no boundary itself, -1 = ignore region0 entirely. grainboundary_edgeX/Y/Z control whether simulation box edges are treated as grainboundaries.")
	DeclVar("ext_grainboundary_edgeX", &ext_grainboundary_edgeX, "Treat X edges of simulation box as boundaries. Ignored if PBC in X direction enabled (default= true)")
	DeclVar("ext_grainboundary_edgeY", &ext_grainboundary_edgeY, "Treat Y edges of simulation box as boundaries. Ignored if PBC in Y direction enabled (default= true)")
	DeclVar("ext_grainboundary_edgeZ", &ext_grainboundary_edgeZ, "Treat Z edges of simulation box as boundaries. Ignored if PBC in Z direction enabled (default= false)")
}

func ext_grainboundaries(startregion, numgrains, offset int, boundarythickness float64, zeroflag int) {
	util.AssertMsg(startregion >= 0 && startregion < NREGION && numgrains > 0 && numgrains <= NREGION-startregion, "invalid grain region range")
	util.AssertMsg(offset >= -startregion && offset <= NREGION-startregion-numgrains, "grain boundary region offset is out of range")
	util.AssertMsg(zeroflag >= -1 && zeroflag <= 1, "zeroflag must be -1, 0 or 1")
	util.AssertMsg(!math.IsNaN(boundarythickness) && !math.IsInf(boundarythickness, 0) && boundarythickness >= 0, "boundary thickness must be finite and nonnegative")
	if boundarythickness == 0 {
		return
	}
	r := &regions
	mesh := r.Mesh()
	size := mesh.Size()
	Nx, Ny, Nz := size[X], size[Y], size[Z]
	cellsize := mesh.CellSize()
	cx, cy, cz := cellsize[X], cellsize[Y], cellsize[Z]

	host := r.HostList()
	orig := make([]byte, len(host))
	copy(orig, host)
	origArr := reshapeBytes(orig, size)

	rx, ry, rz := boundarythickness/cx, boundarythickness/cy, boundarythickness/cz
	// Offsets beyond the box cannot add a new neighbor. For nonperiodic
	// axes, one step outside the box is enough to detect an edge.
	radius := func(r float64, n int) int {
		if r >= float64(n) {
			return n
		}
		return int(r)
	}
	Rx, Ry, Rz := radius(rx, Nx), radius(ry, Ny), radius(rz, Nz)
	offsets := make([][3]int, 0)
	for k := -Rz; k <= Rz; k++ {
		for j := -Ry; j <= Ry; j++ {
			for i := -Rx; i <= Rx; i++ {
				x, y, z := float64(i)/rx, float64(j)/ry, float64(k)/rz
				if x*x+y*y+z*z <= 1 {
					offsets = append(offsets, [3]int{i, j, k})
				}
			}
		}
	}

	for iz := 0; iz < Nz; iz++ {
		for iy := 0; iy < Ny; iy++ {
			for ix := 0; ix < Nx; ix++ {
				reg := int(origArr[iz][iy][ix])

				if zeroflag != 1 && reg == 0 {
					continue
				}

				if reg < startregion || reg >= startregion+numgrains {
					continue
				}

				isBoundary := false
				for _, d := range offsets {
					nx := wrapPBC(ix+d[X], X)
					ny := wrapPBC(iy+d[Y], Y)
					nz := wrapPBC(iz+d[Z], Z)

					outX := nx < 0 || nx >= Nx
					outY := ny < 0 || ny >= Ny
					outZ := nz < 0 || nz >= Nz

					if outX || outY || outZ {
						if (outX && ext_grainboundary_edgeX) || (outY && ext_grainboundary_edgeY) || (outZ && ext_grainboundary_edgeZ) {
							isBoundary = true
							break
						}
						continue
					}

					neighbor := int(origArr[nz][ny][nx])
					if zeroflag == -1 && neighbor == 0 {
						continue
					}
					if neighbor != reg {
						isBoundary = true
						break
					}
				}

				if isBoundary {
					host[iz*Ny*Nx+iy*Nx+ix] = byte(reg + offset)
				}
			}
		}
	}

	// Upload updated host array to GPU
	r.gpuCache.Upload(host)
	r.recordSnapshot(host)
}
