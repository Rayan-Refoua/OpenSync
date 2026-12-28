package autosync

import "math"

// A strong periodic waveform can peak one cycle away from the actual event.
// Use the independently measured phase lag only when the
// existing signal checks passed and all three partitions support the same clock.
// Work on copies so an inconclusive fit leaves the original profile untouched.
func preciseClockFit(p *NativeProfile) *NativeProfile {
	if p.Overlap < 12 || p.VerificationMode != "" {
		return nil
	}
	candidate := *p
	groups := []*[]*Measurement{&candidate.Training, &candidate.Selection, &candidate.Audit}
	for _, group := range groups {
		observations := make([]*Measurement, 0, len(*group))
		for _, m := range *group {
			if !m.Supported {
				continue
			}
			if m.Phase == nil || !m.Phase.Distinct || m.Boundary || (p.Overlap < 30 && m.Wave < .65) ||
				math.Abs(m.Offset-m.Phase.Offset) > .05 {
				return nil
			}
			if p.Overlap >= 30 && !m.Precise {
				return nil
			}
			copy := *m
			copy.Offset = m.Phase.Offset
			copy.Precise = true
			observations = append(observations, &copy)
		}
		if len(observations) < 3 || observations[len(observations)-1].QueryTime-observations[0].QueryTime < p.Overlap/2 {
			return nil
		}
		*group = observations
	}
	models := fitClockModels(candidate.Training, p.Overlap/2)
	if len(models) < 2 {
		return nil
	}
	constant, affine := models[0], models[1]
	// The waveform/phase grid is 0.5 ms. Require agreement within two
	// bins and a clear improvement on both independent partitions.
	const limit = .001
	for _, group := range groups {
		fit := judgeNative(affine, *group, limit, 3)
		if !fit.Passes {
			return nil
		}
		if group != groups[0] {
			baseline := judgeNative(constant, *group, limit, 3)
			if baseline.Passes || *baseline.Median <= *fit.Median+.0005 {
				return nil
			}
		}
	}
	candidate.Models = models
	candidate.Model = affine
	affine.Selection = judgeNative(affine, candidate.Selection, limit, 3)
	audit := judgeNative(affine, candidate.Audit, limit, 3)
	candidate.AuditResult = &audit
	candidate.Limit = limit
	candidate.Status = "validated_relation"
	candidate.Supported = 0
	lo, hi := math.Inf(1), math.Inf(-1)
	var strengths []float64
	for _, group := range groups {
		for _, m := range *group {
			lo = math.Min(lo, m.QueryTime-m.Window/2)
			hi = math.Max(hi, m.QueryTime+m.Window/2)
			strengths = append(strengths, m.Wave-m.Control)
		}
	}
	if hi-lo < .8*p.Overlap {
		return nil
	}
	candidate.Range = []float64{lo, hi}
	candidate.Supported = len(strengths)
	candidate.Confidence = median(strengths)
	candidate.TimingSchedule = "phase_affine_v1"
	return &candidate
}
