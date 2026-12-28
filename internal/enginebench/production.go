package enginebench

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"opensync/internal/acousticverify"
	"opensync/internal/audio"
	"opensync/internal/autosync"
	"opensync/internal/mediatools"
	"opensync/internal/syntheticbench"
)

// The production path receives only source paths and a reference selection.
// Expected times, labels and clock rates are only used after the project is saved.
type productionRun struct {
	Dataset  string  `json:"dataset"`
	Scenario string  `json:"scenario"`
	Status   string  `json:"placement_status"`
	Checks   []Check `json:"checks"`
}

type productionOutput struct {
	models     map[string]autosync.TimeModel
	placements []autosync.NativePlacement
}

func runProduction(out string, sources ...string) (*productionOutput, error) {
	args := append([]string{"--files"}, sources...)
	args = append(args, "--reference", sources[0], "--output", out, "--audio-early-ms", "10", "--audio-late-ms", "10")
	if err := autosync.NativeSyncCommand(context.Background(), args); err != nil {
		return nil, err
	}
	p, err := autosync.LoadNativeProject(filepath.Join(out, "OpenSync.opensync"))
	if err != nil {
		return nil, err
	}
	if len(p.Data.Records) != len(sources) || len(p.Data.Models) != len(sources) {
		return nil, fmt.Errorf("missing recording or model")
	}
	result := &productionOutput{models: map[string]autosync.TimeModel{}}
	for _, m := range p.Data.Models {
		if m.Recording < 0 || m.Recording >= len(sources) {
			return nil, fmt.Errorf("invalid model recording")
		}
		result.models[p.Data.Records[m.Recording].Name] = m
	}
	for _, file := range sources {
		if _, ok := result.models[filepath.Base(file)]; !ok {
			return nil, fmt.Errorf("missing %s", file)
		}
	}
	raw, err := os.ReadFile(filepath.Join(out, "timeline-manifest.json"))
	if err != nil {
		return nil, err
	}
	var manifest struct {
		Placements []autosync.NativePlacement `json:"placements"`
	}
	if err = json.Unmarshal(raw, &manifest); err != nil {
		return nil, err
	}
	result.placements = manifest.Placements
	paths, err := autosync.ExportedAudioPaths(filepath.Join(out, "OpenSync.xml"))
	if err != nil {
		return nil, err
	}
	for _, file := range sources {
		model := result.models[filepath.Base(file)]
		found := false
		for _, placement := range result.placements {
			if placement.Recording == model.Recording && placement.End > placement.Start && placement.Out > placement.In {
				name := file
				if placement.Derivative != nil {
					name = *placement.Derivative
				}
				absolute, err := filepath.Abs(name)
				if err != nil {
					return nil, err
				}
				if !paths[strings.ToLower(filepath.ToSlash(absolute))] {
					return nil, fmt.Errorf("missing XML audio reference for %s", name)
				}
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("missing export range for %s", file)
		}
	}
	return result, nil
}

func linked(a, b autosync.TimeModel) bool {
	return a.Resolved && b.Resolved && a.Component == b.Component && a.ComponentSize >= 2 &&
		!strings.HasPrefix(a.Status, "provisional") && !strings.HasPrefix(b.Status, "provisional")
}

func scoreClock(a, b autosync.TimeModel, duration, offset, ppm float64) Check {
	if !linked(a, b) || autosync.ValidateMapping(a.Knots) != nil || autosync.ValidateMapping(b.Knots) != nil || b.Knots[0][0] > 1e-6 || b.Knots[len(b.Knots)-1][0] < duration-1e-6 {
		return check("native_full_interval", false, "Missing supported timing map")
	}
	inverse := autosync.InverseMapping(a.Knots)
	worst := 0.
	// Check endpoints and interior knots. The error is linear between them.
	times := []float64{0, duration}
	for _, k := range b.Knots {
		if k[0] > 0 && k[0] < duration {
			times = append(times, k[0])
		}
	}
	queryInverse := autosync.InverseMapping(b.Knots)
	for _, k := range a.Knots {
		t := autosync.MapTime(queryInverse, k[1])
		if t > 0 && t < duration {
			times = append(times, t)
		}
	}
	for _, t := range times {
		observed := autosync.MapTime(inverse, autosync.MapTime(b.Knots, t))
		expected := offset + t*(1+ppm/1e6)
		worst = math.Max(worst, math.Abs(observed-expected)*1000)
	}
	return check("native_full_interval", worst <= OffsetToleranceMS, fmt.Sprintf("maximum %.3f ms across %.0f s; limit %.0f ms", worst, duration, OffsetToleranceMS))
}

func productionCases(root, dataset, dir string, cases []syntheticbench.Scenario) []productionRun {
	var results []productionRun
	for _, s := range cases {
		if s.Name != "drift-250ppm" && s.ExpectedOffsetNS != nil && len(s.ValidOffsetsNS) < 2 && s.Name != "triangle-A-C" {
			continue
		}
		ref, query := filepath.Join(dir, s.Reference), filepath.Join(dir, s.Query)
		run := productionRun{Dataset: dataset, Scenario: s.Name}
		sources := []string{ref, query}
		if s.Name == "triangle-A-C" {
			run.Scenario = "three-recording graph"
			sources = append(sources, filepath.Join(dir, "query-clean.wav"))
		}
		result, err := runProduction(filepath.Join(root, "native", dataset, s.Name), sources...)
		if err != nil {
			run.Checks = []Check{check("native_sync_and_export", false, err.Error())}
		} else {
			a, b := result.models[s.Reference], result.models[s.Query]
			run.Status = b.Status
			switch {
			case s.ExpectedOffsetNS == nil || len(s.ValidOffsetsNS) > 1:
				run.Checks = []Check{check("no_automatic_placement", !linked(a, b) && !b.Resolved, b.Status)}
			case s.Name == "drift-250ppm":
				run.Checks = []Check{scoreClock(a, b, 22, float64(*s.ExpectedOffsetNS)/1e9, 250)}
			default:
				c := result.models["query-clean.wav"]
				run.Checks = []Check{scoreClock(a, b, 22, float64(*s.ExpectedOffsetNS)/1e9, 0), scoreClock(a, c, 22, 4.375, 0), scoreClock(c, b, 22, 3.75, 0)}
			}
		}
		results = append(results, run)
	}
	return results
}

// Re-decode the exported WAV. Verify the signal itself at three locations,
// independently of the duration reported by the renderer or the project.
func checkRendered(ref, derivative, out string, fixture syntheticbench.TimingFixture, worst *float64) error {
	ffmpeg, err := mediatools.Find("ffmpeg")
	if err != nil {
		return err
	}
	path := filepath.Join(out, "decoded.wav")
	cmd := exec.Command(ffmpeg, "-v", "error", "-nostdin", "-i", derivative, "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", path)
	if err := cmd.Run(); err != nil {
		return err
	}
	a, err := audio.Open(ref)
	if err != nil {
		return err
	}
	defer a.Close()
	b, err := audio.Open(path)
	if err != nil {
		return err
	}
	defer b.Close()
	duration := float64(fixture.DurationSeconds) * (1 + fixture.DriftPPM/1e6)
	if math.Abs(float64(b.Frames())/16000-duration) > .004 {
		return fmt.Errorf("incorrect rendered duration")
	}
	for _, t := range []float64{1, duration / 2, duration - 2} {
		m, err := acousticverify.Measure(a, b, acousticverify.Probe{QueryStartNS: int64(t * 1e9), OffsetNS: fixture.OffsetNS, WindowNS: 1e9, RadiusNS: 100000000})
		if err != nil {
			return err
		}
		*worst = math.Max(*worst, math.Abs(float64(m.MeasuredNS-fixture.OffsetNS))/1e6)
		if *worst > OffsetToleranceMS || math.Abs(m.Correlation) < .1 {
			return fmt.Errorf("rendered audio at %.1f s: error %.3f ms, correlation %.3f", t, float64(m.MeasuredNS-fixture.OffsetNS)/1e6, m.Correlation)
		}
	}
	return nil
}

func productionTiming(root, dir string, f syntheticbench.TimingFixture) productionRun {
	out := filepath.Join(root, "native", "timing", f.Name)
	run := productionRun{Dataset: "timing", Scenario: f.Name}
	ref, query := filepath.Join(dir, f.Reference), filepath.Join(dir, f.Query)
	result, err := runProduction(out, ref, query)
	if err != nil {
		run.Checks = []Check{check("native_sync_and_export", false, err.Error())}
		return run
	}
	a, b := result.models[f.Reference], result.models[f.Query]
	run.Status = b.Status
	run.Checks = append(run.Checks, scoreClock(a, b, float64(f.DurationSeconds), float64(f.OffsetNS)/1e9, f.DriftPPM))
	var derivative string
	for _, p := range result.placements {
		if p.Recording == b.Recording && p.Derivative != nil {
			derivative = *p.Derivative
		}
	}
	if f.DriftPPM == 0 {
		run.Checks = append(run.Checks, check("no_unnecessary_correction", derivative == "", "Zero drift must keep the original"))
		return run
	}
	worst := 0.
	if derivative == "" || derivative == query {
		err = fmt.Errorf("missing corrected WAV")
	} else {
		err = checkRendered(ref, derivative, out, f, &worst)
	}
	detail := fmt.Sprintf("Corrected WAV start, middle and end: maximum %.3f ms; limit 4 ms", worst)
	if err != nil {
		detail = err.Error()
	}
	run.Checks = append(run.Checks, check("end_to_end_drift_correction", err == nil, detail))
	return run
}
