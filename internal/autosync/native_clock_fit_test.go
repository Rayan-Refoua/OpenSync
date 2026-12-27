package autosync

import (
	"math"
	"testing"
)

func clockFixture(slope float64) *NativeProfile {
	p := &NativeProfile{Overlap: 22}
	for i, group := range []*[]*Measurement{&p.Training, &p.Selection, &p.Audit} {
		for j := 0; j < 4; j++ {
			t := (float64(i+3*j) + .5) * 22 / 12
			offset := 4.375 + t*slope
			m := &Measurement{QueryTime: t, Window: 1.6, Offset: offset, Wave: .87, Control: .1, Supported: true, Precise: true, Phase: &PhaseEvidence{Offset: offset, Distinct: true}}
			if j == 0 {
				m.Offset += .03
				m.Precise = false
			}
			*group = append(*group, m)
		}
	}
	return p
}

func TestPhaseClockRequiresIndependentImprovement(t *testing.T) {
	for _, slope := range []float64{-.00025, .00025} {
		p := clockFixture(slope)
		got := preciseClockFit(p)
		if got == nil || got.Model.Kind != "affine" || math.Abs(got.Model.Slope-slope) > 1e-10 || !got.AuditResult.Passes || !got.Model.Selection.Passes {
			t.Fatalf("clock fit rejected: %+v", got)
		}
		if p.Training[0].Precise || p.Training[0].Offset == got.Training[0].Offset {
			t.Fatal("original evidence mutated")
		}
	}
	for _, test := range []struct {
		name   string
		change func(*NativeProfile)
	}{
		{"contradictory audit", func(p *NativeProfile) { p.Audit[1].Phase.Offset += .01 }},
		{"contradictory selection", func(p *NativeProfile) { p.Selection[1].Phase.Offset += .01 }},
		{"ambiguous phase", func(p *NativeProfile) { p.Training[0].Phase.Distinct = false }},
		{"limited independent support", func(p *NativeProfile) { p.Audit = p.Audit[:2] }},
		{"weak waveform", func(p *NativeProfile) { p.Selection[1].Wave = .2 }},
		{"implausible slope", func(p *NativeProfile) { *p = *clockFixture(.005) }},
		{"constant clock", func(p *NativeProfile) { *p = *clockFixture(0) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			p := clockFixture(.00025)
			test.change(p)
			if got := preciseClockFit(p); got != nil {
				t.Fatalf("unjustified clock fit: %+v", got)
			}
		})
	}
}
