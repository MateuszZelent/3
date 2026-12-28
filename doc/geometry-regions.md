# Geometry and region compatibility

These changes affect scripts written for this fork at commit `487848da` or earlier.

## Masks and moving windows

- Image and voxel masks include the lower face and exclude the upper face of each cell. Periodic copies follow the same rule. `ImageShape` composites transparent pixels onto white before selecting dark pixels.
- `ShapeFromRegion(id)` captures the region definitions at the time of the call. Later edits leave that shape unchanged. `ext_AllRegionShapes()` captures the discretized map within the current window. Single-cell edits, loaded regions and grain boundaries retain their original physical coordinates when the grid changes.
- `Shift(n)` moves the contents by a signed number of cells along X. `YShift(n)` does the same along Y. Positive shifts expose the left or bottom edge. A disabled `ShiftRegions` or `ShiftGeom` keeps that layer fixed through a subsequent resize. Zero shifts have no effect.
- When resizing a mesh, the engine samples the old magnetization at the new cell centers. It extends the nearest edge value outside the old box. Use a single `SetMesh` call to change resolution at fixed physical size. Separate calls can crop the old state at the intermediate size.

## Volume and averages

- `EdgeSmooth = n` for positive n samples all n³ subcell centers in each cell, including newly exposed edges. This can take longer for large n. Zero selects the cell center. Each cell still has one material ID.
- Geometry imported with `ext_InitGeomFromOVF` must contain finite fractions from 0 to 1. On resize the engine integrates the original fractions over the overlap with each destination cell. Volume outside the source box contributes zero.
- `m.Region(i).Average()` and `m.Comp(c).Region(i).Average()` weight cells by their magnetic fill fraction. Use `AverageBox()` on the same region to include every cell with equal weight as in older versions. Material parameters and applied fields keep their unweighted regional average. A region with zero weight returns zero.
- Assigning a new function of time updates its value on the next read, even at unchanged simulation time. A zero or nonfinite direction in a magnetic cell is invalid for `m.SetCell` and `m.SetRegion`.

## Grain maps

`ext_make3dgrainsVersion` is now 2. A nonempty sampling domain gets at least one center, with distinct centers sampled without replacement. An empty mask leaves the existing map unchanged. The same seed can produce a different map than in version 1. To reuse an earlier map, load its saved region OVF on the original mesh with `regions.LoadFile`.

The second argument of `ext_grainboundaries(start, count, offset, thickness, zeroflag)` counts consecutive IDs. For example, `start = 1` and `count = 2` select IDs 1 and 2. Both the selected range and its offset must fit in 0 through 255. Older scripts that relied on an extra upper endpoint need to increase the count by one.
