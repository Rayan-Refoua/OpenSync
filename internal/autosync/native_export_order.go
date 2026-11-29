package autosync

// Only reorder disconnected blocks. A cycle leaves the remaining blocks in
// their deterministic fallback order. No successor link sets a time offset.
func OrderUnmatchedComponents(records []MediaRecord, byRecording map[int]int, components []int) []int {
	groups, keys := continuitySeries(records)
	dependencies := map[int]map[int]bool{}
	for _, key := range keys {
		series := groups[key]
		var previous int
		havePrevious := false
		for i, entry := range series {
			if (i > 0 && series[i-1].sequence == entry.sequence) ||
				(i+1 < len(series) && series[i+1].sequence == entry.sequence) {
				continue
			}
			component, ok := byRecording[entry.id]
			if !ok {
				continue
			}
			if havePrevious && previous != component {
				if dependencies[component] == nil {
					dependencies[component] = map[int]bool{}
				}
				dependencies[component][previous] = true
			}
			previous, havePrevious = component, true
		}
	}
	ordered := make([]int, 0, len(components))
	placed := map[int]bool{}
	for len(ordered) < len(components) {
		found := false
		for _, c := range components {
			if placed[c] || len(dependencies[c]) != 0 {
				continue
			}
			ordered = append(ordered, c)
			placed[c] = true
			found = true
			for _, d := range dependencies {
				delete(d, c)
			}
			break
		}
		if !found {
			for _, c := range components {
				if !placed[c] {
					ordered = append(ordered, c)
				}
			}
			break
		}
	}
	return ordered
}
