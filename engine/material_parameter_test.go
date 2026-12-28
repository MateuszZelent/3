package engine

import (
	"math"
	"testing"
)

func TestMaterialTimeReplacementInvalidatesDerivedAtSameTime(t *testing.T) {
	oldTime := Time
	defer func() { Time = oldTime }()
	Time = 0

	var scalar RegionwiseScalar
	scalar.regionwise.init(1, "test scalar", "", nil)
	var derivedScalar DerivedParam
	derivedScalar.init(1, []parent{&scalar}, func(d *DerivedParam) {
		d.cpu_buf[0][0] = 2 * float32(scalar.GetRegion(0))
	})
	scalar.SetRegionFuncGo(0, func() float64 { return 3 + Time })
	if got := derivedScalar.GetRegion(0)[0]; got != 6 {
		t.Fatalf("initial derived value = %g, want 6", got)
	}
	scalar.SetRegionFuncGo(0, func() float64 { return 7 + Time })
	if got := derivedScalar.GetRegion(0)[0]; got != 14 {
		t.Fatalf("replacement derived value at same time = %g, want 14", got)
	}
	Time = 1
	if got := derivedScalar.GetRegion(0)[0]; got != 16 {
		t.Fatalf("derived value at new time = %g, want 16", got)
	}

	var vector RegionwiseVector
	vector.regionwise.init(3, "test vector", "", nil)
	var derivedVector DerivedParam
	derivedVector.init(3, []parent{&vector}, func(d *DerivedParam) {
		for c, value := range vector.GetRegion(0) {
			d.cpu_buf[c][0] = float32(value)
		}
	})
	vector.SetRegionFn(0, func() [3]float64 { return [3]float64{Time, 2, 3} })
	if got := derivedVector.GetRegion(0); got[0] != 1 || got[1] != 2 || got[2] != 3 {
		t.Fatalf("initial vector = %v", got)
	}
	vector.SetRegionFn(0, func() [3]float64 { return [3]float64{4, Time, 6} })
	if got := derivedVector.GetRegion(0); got[0] != 4 || got[1] != 1 || got[2] != 6 {
		t.Fatalf("replacement vector at same time = %v", got)
	}
}

func TestMaterialRegionValidationAndUniformSentinel(t *testing.T) {
	oldTime := Time
	defer func() { Time = oldTime }()
	Time = 0
	var scalar RegionwiseScalar
	scalar.regionwise.init(1, "test scalar", "", nil)
	scalar.SetRegionFuncGo(-1, func() float64 { return 5 + Time })
	if got := scalar.GetRegion(NREGION - 1); got != 5 {
		t.Fatalf("uniform scalar = %g, want 5", got)
	}
	scalar.SetRegionValueGo(-1, 8)
	if got := scalar.GetRegion(0); got != 8 {
		t.Fatalf("uniform constant = %g, want 8", got)
	}
	var vector RegionwiseVector
	vector.regionwise.init(3, "test vector", "", nil)
	vector.SetRegionFn(-1, func() [3]float64 { return [3]float64{1, 2, 3} })
	if got := vector.GetRegion(NREGION - 1); got != [3]float64{1, 2, 3} {
		t.Fatalf("uniform vector = %v", got)
	}
	var field Excitation
	field.perRegion.regionwise.init(3, "test field", "", nil)
	field.SetRegionFn(-1, func() [3]float64 { return [3]float64{2, 1, 0} })
	if got := field.getRegion(NREGION - 1); got[0] != 2 || got[1] != 1 || field.Revision() != 1 {
		t.Fatalf("uniform field = %v, revision = %d", got, field.Revision())
	}
	var excitation ScalarExcitation
	excitation.perRegion.regionwise.init(1, "test excitation", "", nil)
	excitation.SetRegionFn(-1, func() [3]float64 { return [3]float64{9 + Time} })
	if got := excitation.getRegion(NREGION - 1)[0]; got != 9 || math.IsNaN(got) {
		t.Fatalf("uniform scalar excitation = %g", got)
	}
	if excitation.Region(0).NComp() != 1 {
		t.Fatal("scalar excitation region has wrong component count")
	}
	for _, test := range []struct {
		name string
		call func()
	}{
		{"negative region", func() { scalar.SetRegionValueGo(-2, 1) }},
		{"large region", func() { scalar.SetRegionFuncGo(NREGION, func() float64 { return 1 }) }},
		{"vector region", func() { vector.SetRegionFn(NREGION, func() [3]float64 { return [3]float64{} }) }},
		{"out of range lookup", func() { scalar.GetRegion(NREGION) }},
		{"regional query", func() { scalar.Region(NREGION) }},
		{"negative query", func() { excitation.Region(-1) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			defer func() {
				if _, ok := recover().(UserErr); !ok {
					t.Fatal("expected invalid region to panic")
				}
			}()
			test.call()
		})
	}
}
