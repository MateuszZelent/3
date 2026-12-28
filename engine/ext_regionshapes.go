package engine

func init() {
	DeclFunc("ext_AllRegionShapes", ext_AllRegionShapes, "Returns a function that gives the shape of each region. Does not automatically update if the region is redefined or moved with Shift. Call as: allregions := ext_AllRegionShapes(); shape := allregions(i); on seperate lines. Note: double parentheses as ext_AllRegionShapes()(i) are not supported in mx3 scripts and must be split across two lines.")
}

func ext_AllRegionShapes() func(int) Shape {
	arr := regions.HostList()
	// This snapshot is addressed in the current laboratory frame even when
	// ShiftRegions is disabled and the region grid has a different origin.
	g := currentRegionGrid(TotalShift, TotalYShift)

	return func(region int) Shape {
		defRegionId(region)

		return func(x, y, z float64) bool {
			i, ok := g.index(x, y, z)
			return ok && arr[i] == byte(region)
		}
	}
}
