package autosync

import (
	"reflect"
	"testing"
)

func TestCorroborationReviewIdentifiesOnlyIsolatedAdjustableMisses(t *testing.T) {
	checks := corroborationChecks(.05, 1, 2, 20)
	want := []TimingReviewCheck{{"timing_tolerance", 50, 25}, {"selection_windows", 1, 2}, {"precise_training_windows", 2, 3}}
	if !reflect.DeepEqual(checks, want) || len(corroborationChecks(.025, 2, 2, 11)) != 0 {
		t.Fatalf("unexpected timing gates: %+v", checks)
	}
	var settings VerificationSettings
	if err := settings.normalize(); err != nil {
		t.Fatal(err)
	}
	near := Measurement{Wave: .4, Flux: .236, Control: .15, Controls: 2, Offset: 5.01}
	conflict := near
	conflict.Offset, conflict.Flux = 5.2, .249
	multiple := near
	multiple.Wave, multiple.Flux = .08, .249
	unstable := near
	unstable.Flux = .249
	p := NativeProfile{
		Model:     &NativeRelationModel{Kind: "constant", Offset: 5},
		Selection: []*Measurement{&near, &conflict, &multiple},
		Training:  []*Measurement{&unstable},
	}
	want = []TimingReviewCheck{{"minFlux", .236, .25}}
	if got := p.corroborationTuning(checks, settings); !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected tuning evidence: %+v", got)
	}
}
