package autosync

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"opensync/internal/researchmatch"
	"os"

	"path/filepath"
	"sort"
	"strings"
	"sync"
)

type NativeDistributedPair struct {
	ExcludedOccupiedOffsets []researchmatch.OffsetSpan `json:"excluded_occupied_offsets,omitempty"`
	Reference               int                        `json:"reference"`
	Query                   int                        `json:"query"`
	researchmatch.DistributedResult
	Digest     string `json:"input_digest"`
	ReviewOnly bool   `json:"review_only,omitempty"`
}
type NativeDistributedReport struct {
	Version                string                  `json:"version"`
	Digest                 string                  `json:"input_digest"`
	Pairs                  []NativeDistributedPair `json:"pairs"`
	Deferred               []map[string]any        `json:"deferred"`
	SecondsBudget          int                     `json:"reference_seconds_budget_per_query"`
	PairBudget             int                     `json:"pair_budget_per_query"`
	VerificationCandidates int                     `json:"fine_verification_candidates_per_pair"`
	OriginalRead           bool                    `json:"original_media_read"`
	Channels               string                  `json:"channel_policy"`
	Status                 string                  `json:"status"`
	Baseline               bool                    `json:"baseline_positions_used"`
	ProjectBudgetHours     float64                 `json:"project_budget_reference_hours,omitempty"`
	ScheduledRefHours      float64                 `json:"scheduled_reference_hours,omitempty"`
}

func distributedFeatures(ctx context.Context, source, path string, schedule func(int, func(int))) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	tool, err := mediaTool("ffmpeg")
	if err != nil {
		return err
	}
	command := mediaCommandContext(ctx, tool, "-nostdin", "-v", "error", "-threads", "1", "-i", source, "-map", "0:a:0", "-vn", "-ar", "8000", "-ac", "1", "-f", "f32le", "-")
	var stderr strings.Builder
	command.Stderr = &stderr
	pipe, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	temp, err := os.Create(path + ".partial")
	if err != nil {
		return err
	}
	defer temp.Close()
	if err = command.Start(); err != nil {
		return err
	}
	if err = researchmatch.WriteDistributedMono(pipe, temp, schedule); err != nil {
		command.Process.Kill()
		command.Wait()
		return err
	}
	if _, err = io.Copy(io.Discard, pipe); err != nil {
		command.Process.Kill()
		command.Wait()
		return err
	}
	if err = command.Wait(); err != nil {
		return fmt.Errorf("distributed decoding: %w: %s", err, stderr.String())
	}
	if err = temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}
func runNativeDistributed(ctx context.Context, records []MediaRecord, layout []NativeLayout, envelope []NativePair, out string, schedule func(int, func(int)), profiles []NativeProfilePair, occupancy occupiedSearch) (*NativeDistributedReport, error) {
	settings := analysisSettings(ctx)
	forensic := settings.Recovery == "forensic"
	if forensic {
		occupancy = occupiedSearch{}
	}
	identities := []any{}
	for _, r := range records {
		identities = append(identities, []any{r.ID, r.CacheSHA})
	}
	inputs := []any{researchmatch.DistributedVersion, "heldout-onsets-v3", settings.Recovery, settings.LongReferenceHours, identities, layout, settings.Verification}
	if settings.RecoveryReferenceHours > 0 {
		inputs = append(inputs, []any{"project-budget-v1", settings.RecoveryReferenceHours})
	}
	if key := occupancy.cacheKey(records); key != nil {
		inputs = append(inputs, key)
	}
	raw, err := json.Marshal(inputs)
	if err != nil {
		return nil, err
	}
	identity := shaBytes(raw)
	saved := filepath.Join(out, "distributed-discovery.json")
	if data, err := workspaceRead(ctx, saved); err == nil {
		var report NativeDistributedReport
		if err = json.Unmarshal(data, &report); err != nil {
			return nil, err
		}
		if report.Digest == identity {
			return &report, nil
		}
	}
	if settings.Recovery == "off" {
		report := &NativeDistributedReport{Version: researchmatch.DistributedVersion, Digest: identity, Status: "DISABLED_BY_USER"}
		fmt.Println("DISTRIBUTED: disabled by user")
		return report, workspaceJSON(ctx, saved, report)
	}
	pairBudget, mediumBudget, secondsBudget, longBudget, maxDuration := 8, 2, 3600., 540000., 299.
	switch settings.Recovery {
	case "quick":
		pairBudget, mediumBudget, secondsBudget, longBudget, maxDuration = 4, 0, 1800, 90000, 60
	case "deep":
		pairBudget, mediumBudget, secondsBudget, longBudget = 16, 4, 7200, 1080000
	}
	if settings.LongReferenceHours > 0 {
		longBudget = settings.LongReferenceHours * 3600
	}
	folder := filepath.Join(out, researchmatch.DistributedVersion)
	if err := workspaceMkdir(ctx, folder, 0755); err != nil {
		return nil, err
	}
	targets := []int{}
	established := map[int]bool{}
	bridgeSize := map[int]int{}
	for _, m := range layout {
		established[m.Recording] = !strings.HasPrefix(m.Status, "unresolved") && !strings.HasPrefix(m.Status, "provisional") && m.ComponentSize > 1
		d := records[m.Recording].Duration
		if strings.HasPrefix(m.Status, "unresolved") && d >= 1.2 && d <= maxDuration && (!forensic || records[m.Recording].Audio != nil) {
			targets = append(targets, m.Recording)
			bridgeSize[m.Recording] = m.ComponentSize
		}
	}
	strength := map[[2]int]float64{}
	for _, p := range envelope {
		v := 0.
		for _, c := range p.Candidates {
			v = max(v, c.EnvelopeScore)
		}
		strength[[2]int{p.Reference, p.Query}] = v
	}
	// Spend the shared extension budget on stronger long-reference hints
	// before falling back to filename/inventory order.
	priority := map[int]float64{}
	for pair, v := range strength {
		if established[pair[0]] && records[pair[0]].Duration > 3600 && records[pair[0]].Duration <= 9000 {
			priority[pair[1]] = max(priority[pair[1]], v)
		}
	}
	sort.Slice(targets, func(i, j int) bool {
		a, b := targets[i], targets[j]
		if (priority[a] > 0) != (priority[b] > 0) {
			return priority[a] > 0
		}
		if bridgeSize[a] != bridgeSize[b] {
			return bridgeSize[a] > bridgeSize[b]
		}
		if priority[a] != priority[b] {
			return priority[a] > priority[b]
		}
		return a < b
	})
	pairs := [][2]int{}
	deferred := []map[string]any{}
	needed := map[int]bool{}
	refsByQuery := make(map[int][]int, len(targets))
	for _, q := range targets {
		refs := []int{}
		for r := range records {
			if r != q && records[r].Audio != nil && records[r].Duration >= records[q].Duration {
				refs = append(refs, r)
			}
		}
		sort.Slice(refs, func(i, j int) bool {
			a, b := refs[i], refs[j]
			sa, sb := strength[[2]int{a, q}], strength[[2]int{b, q}]
			if sa != sb {
				return sa > sb
			}
			if established[a] != established[b] {
				return established[a]
			}
			return records[a].ID < records[b].ID
		})
		refsByQuery[q] = refs
	}
	var longPairs [][2]int
	if !forensic {
		longPairs = planLongReferenceCoverage(records, targets, refsByQuery, established, longBudget)
	}
	anchors := make(map[[2]int]bool, len(longPairs))
	for _, pair := range longPairs {
		pairs = append(pairs, pair)
		anchors[pair] = true
		needed[pair[0]], needed[pair[1]] = true, true
		longBudget -= records[pair[0]].Duration
	}
	reviewPairs := map[[2]int]bool{}
	if settings.Recovery != "quick" && !forensic {
		for _, pair := range longReviewSearches(records, layout, profiles, anchors, longBudget) {
			pairs = append(pairs, pair)
			anchors[pair] = true
			reviewPairs[pair] = true
			needed[pair[0]], needed[pair[1]] = true, true
		}
	}
	for _, q := range targets {
		refs := refsByQuery[q]
		used, selected := 0., 0
		limit := pairBudget
		if records[q].Duration > 60 {
			limit = mediumBudget
		}
		for _, r := range refs {
			if anchors[[2]int{r, q}] || (!forensic && records[q].Duration > 60 && !established[r]) {
				continue
			}
			if !forensic && (selected >= limit || used+records[r].Duration > secondsBudget) {
				deferred = append(deferred, map[string]any{"reference": r, "query": q, "reason": "discovery_compute_budget", "coverage": "unsearched"})
				continue
			}
			pairs = append(pairs, [2]int{r, q})
			needed[r] = true
			needed[q] = true
			used += records[r].Duration
			selected++
		}
	}
	remaining := math.Inf(1)
	if settings.RecoveryReferenceHours > 0 {
		remaining = settings.RecoveryReferenceHours * 3600
		pairs, deferred = capDistributedPairs(records, pairs, &remaining, deferred, "spectral")
		clear(needed)
		for _, pair := range pairs {
			needed[pair[0]], needed[pair[1]] = true, true
		}
	}
	ids := []int{}
	paths := map[int]string{}
	for i := range needed {
		ids = append(ids, i)
		paths[i] = filepath.Join(folder, records[i].CacheSHA+".features")
	}
	sort.Ints(ids)
	uniqueIDs := ids[:0]
	seenPath := map[string]bool{}
	for _, i := range ids {
		if !seenPath[paths[i]] {
			seenPath[paths[i]] = true
			uniqueIDs = append(uniqueIDs, i)
		}
	}
	ids = uniqueIDs
	// Choose the same deduplicated IDs and search budget, then start costly
	// conversions first so a long recorder is less likely to stall the tail.
	sort.SliceStable(ids, func(i, j int) bool { return records[ids[i]].Duration > records[ids[j]].Duration })
	errs := make([]error, len(ids))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < min(4, nativeWorkers(len(ids))); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				i := ids[j]
				if workspaceExists(ctx, paths[i]) {
					continue
				}
				if ctx.Err() == nil {
					errs[j] = scheduledDistributedFeatures(ctx, records[i], paths[i], schedule)
				}
			}
		}()
	}
	for i := range ids {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	results, err := runDistributedPairs(ctx, records, pairs, paths, folder, schedule, false, occupancy)
	if err != nil {
		return nil, err
	}
	for i, p := range results {
		results[i].ReviewOnly = reviewPairs[[2]int{p.Reference, p.Query}]
	}
	var nearby [][2]int
	if settings.Recovery != "quick" {
		nearby = neighboringOnsetSearches(records, layout, paths, results)
	}
	if settings.RecoveryReferenceHours > 0 {
		nearby, deferred = capDistributedPairs(records, nearby, &remaining, deferred, "neighboring_onset")
	}
	if len(nearby) > 0 {
		fmt.Printf("DISTRIBUTED: %d neighboring-recording searches\n", len(nearby))
		additional, err := runDistributedPairs(ctx, records, nearby, paths, folder, schedule, true, occupancy)
		if err != nil {
			return nil, err
		}
		results = append(results, additional...)
	}
	report := &NativeDistributedReport{
		Version: researchmatch.DistributedVersion, Digest: identity, Pairs: results, Deferred: deferred,
		SecondsBudget: int(secondsBudget) + 18000, PairBudget: max(pairBudget+1, mediumBudget+2),
		VerificationCandidates: 3, Channels: "cached_mono_first_pass", Status: "DISCOVERY_ONLY",
		ProjectBudgetHours: settings.RecoveryReferenceHours,
	}
	if forensic {
		report.SecondsBudget, report.PairBudget = 0, 0
	}
	if settings.RecoveryReferenceHours > 0 {
		report.ScheduledRefHours = (settings.RecoveryReferenceHours*3600 - remaining) / 3600
	}
	if err := workspaceJSON(ctx, saved, report); err != nil {
		return nil, err
	}
	pruned := 0
	for _, result := range results {
		if len(result.ExcludedOccupiedOffsets) > 0 {
			pruned++
		}
	}
	summary := fmt.Sprintf("Distributed recovery ran %d searches. %d searches skipped occupied time ranges.", len(results), pruned)
	fmt.Println(summary)
	observe(ctx, ProgressEvent{Kind: "source", Detail: summary})
	return report, nil
}

func capDistributedPairs(records []MediaRecord, pairs [][2]int, remaining *float64, deferred []map[string]any, stage string) ([][2]int, []map[string]any) {
	selected := pairs[:0]
	for _, pair := range pairs {
		cost := records[pair[0]].Duration
		if cost > *remaining {
			deferred = append(deferred, map[string]any{
				"reference": pair[0], "query": pair[1], "reason": "project_reference_budget",
				"coverage": "unsearched", "stage": stage, "reference_seconds": cost,
			})
			continue
		}
		*remaining -= cost
		selected = append(selected, pair)
	}
	return selected, deferred
}

// Use spare long-reference capacity on acoustically promising pairs that
// did not get a search because their recorder belongs to a local group.
func longReviewSearches(records []MediaRecord, layout []NativeLayout, profiles []NativeProfilePair, searched map[[2]int]bool, budget float64) [][2]int {
	models := make(map[int]NativeLayout, len(layout))
	for _, m := range layout {
		models[m.Recording] = m
	}
	type hint struct {
		pair  [2]int
		score float64
	}
	var hints []hint
	count := func(windows []*Measurement, precise bool) int {
		n := 0
		for _, w := range windows {
			if w.Supported && (!precise || w.Precise) {
				n++
			}
		}
		return n
	}
	for _, p := range profiles {
		r, q := p.Reference, p.Query
		key := [2]int{r, q}
		if searched[key] || models[q].Status != "unresolved_no_supported_relation" || models[r].Status != "unresolved_disconnected_group" ||
			records[q].Duration < 8 || records[q].Duration > 60 || records[r].Duration <= 3600 || records[r].Duration > min(9000, budget) {
			continue
		}
		for _, h := range p.Profiles {
			if count(h.Training, true) >= 2 && count(h.Selection, false) >= 2 && count(h.Audit, false) >= 3 && count(h.Audit, true) >= 1 {
				hints = append(hints, hint{key, h.Prior.Strength})
				break
			}
		}
	}
	sort.SliceStable(hints, func(i, j int) bool { return hints[i].score > hints[j].score })
	var pairs [][2]int
	used := map[int]bool{}
	for _, h := range hints {
		r, q := h.pair[0], h.pair[1]
		if !used[q] && records[r].Duration <= budget {
			pairs = append(pairs, h.pair)
			used[q] = true
			budget -= records[r].Duration
			if len(pairs) == 12 {
				break
			}
		}
	}
	return pairs
}

func runDistributedPairs(ctx context.Context, records []MediaRecord, pairs [][2]int, paths map[int]string, folder string, schedule func(int, func(int)), forceOnset bool, occupancy occupiedSearch) ([]NativeDistributedPair, error) {
	results := make([]NativeDistributedPair, len(pairs))
	errs := make([]error, len(pairs))
	jobs := make(chan int)
	var wg sync.WaitGroup
	var checkpointLocks sync.Map
	searchPair := func(i int) {
		p := pairs[i]
		excluded := occupancy.excluded(records, p[0], p[1])
		identity := fmt.Sprintf("%s:heldout-onsets-v2:%t:%s:%s", researchmatch.DistributedVersion, forceOnset, records[p[0]].CacheSHA, records[p[1]].CacheSHA)
		if len(excluded) != 0 {
			identity += fmt.Sprintf(":occupied-v1:%v", excluded)
		}
		digest := shaBytes([]byte(identity))
		path := filepath.Join(folder, digest+".json")
		// Recordings can contain the same PCM. Serialize writers to the
		// shared checkpoint so duplicates reuse the completed search.
		entry, _ := checkpointLocks.LoadOrStore(digest, new(sync.Mutex))
		lock := entry.(*sync.Mutex)
		lock.Lock()
		defer lock.Unlock()
		if ctx.Err() != nil {
			return
		}
		var result researchmatch.DistributedResult
		if data, err := workspaceRead(ctx, path); err == nil {
			errs[i] = json.Unmarshal(data, &result)
		} else {
			ref, err := openDistributedWorkspace(ctx, paths[p[0]])
			if err != nil {
				errs[i] = err
				return
			}
			defer ref.Close()
			query, err := openDistributedWorkspace(ctx, paths[p[1]])
			if err != nil {
				errs[i] = err
				return
			}
			defer query.Close()
			result, errs[i] = researchmatch.SearchDistributedExcluding(ref, query, schedule, false, excluded)
			if errs[i] == nil && (forceOnset || shouldSearchOnsets(records[p[0]].Duration, records[p[1]].Duration, result.Peaks)) {
				onset, err := researchmatch.SearchDistributedExcluding(ref, query, schedule, true, excluded)
				result.OnsetPeaks, errs[i] = onset.Peaks, err
			}
			if errs[i] == nil {
				errs[i] = workspaceJSON(ctx, path, result)
			}
		}
		results[i] = NativeDistributedPair{Reference: p[0], Query: p[1], DistributedResult: result, Digest: digest, ExcludedOccupiedOffsets: excluded}
	}
	for w := 0; w < min(8, nativeWorkers(len(pairs))); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				if ctx.Err() != nil {
					continue
				}
				searchPair(i)
			}
		}()
	}
	for i := range pairs {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return results, nil
}

func shouldSearchOnsets(reference, query float64, peaks []researchmatch.DistributedPeak) bool {
	return query >= 8 && (reference > 3600 || (len(peaks) >= 2 && peaks[0].BackgroundZ >= 6 && peaks[0].Score >= 1.08*peaks[1].Score))
}

func neighboringOnsetSearches(records []MediaRecord, layout []NativeLayout, paths map[int]string, results []NativeDistributedPair) [][2]int {
	ids := make(map[string]int, len(records))
	for i, r := range records {
		ids[r.ID] = i
	}
	neighbors := map[int][]int{}
	for _, link := range continuityEvidence(records, layout) {
		if link.Relation == "successor" && link.Status == "proposed" && link.MissingCounters == 0 {
			a, b := ids[link.Before], ids[link.After]
			neighbors[a] = append(neighbors[a], b)
			neighbors[b] = append(neighbors[b], a)
		}
	}
	targets := map[int]bool{}
	for _, m := range layout {
		targets[m.Recording] = m.Status == "unresolved_no_supported_relation"
	}
	searched := map[[2]int]bool{}
	for _, pair := range results {
		searched[[2]int{pair.Reference, pair.Query}] = true
	}
	var planned [][2]int
	for _, pair := range results {
		r := pair.Reference
		if _, ok := researchmatch.DistinctOnsetPeak(pair.OnsetPeaks); !ok || pair.ReviewOnly || records[r].Duration > 3600 {
			continue
		}
		for _, q := range neighbors[pair.Query] {
			key := [2]int{r, q}
			if r == q || searched[key] || !targets[q] || paths[q] == "" || records[q].Duration < 8 || records[q].Duration > min(299, records[r].Duration) {
				continue
			}
			planned = append(planned, key)
			searched[key] = true
			targets[q] = false
			if len(planned) == 32 {
				return planned
			}
		}
	}
	return planned
}

// Exhaust first useful long-anchor opportunities across queries before
// spending any shared budget on a second long reference for one query.
func planLongReferenceCoverage(records []MediaRecord, targets []int, refs map[int][]int, established map[int]bool, remaining float64) [][2]int {
	pairs := [][2]int{}
	first := map[int]int{}
	choose := func(q int, primary bool) {
		for _, r := range refs[q] {
			duration := records[r].Duration
			previous, seen := first[q]
			if (primary && !established[r]) || (seen && previous == r) ||
				duration <= 3600 || duration > 9000 || duration > remaining {
				continue
			}
			pairs = append(pairs, [2]int{r, q})
			remaining -= duration
			if !seen {
				first[q] = r
			}
			break
		}
	}
	for _, q := range targets {
		choose(q, true)
	}
	// Medium clips can also search an unplaced long recorder. Prioritize
	// those that still have no long-reference attempt.
	for _, q := range targets {
		if _, seen := first[q]; !seen && records[q].Duration > 60 {
			choose(q, false)
		}
	}
	for _, q := range targets {
		if records[q].Duration > 60 {
			if r, seen := first[q]; seen && established[r] {
				choose(q, false)
			}
		}
	}
	return pairs
}
