package autosync

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

type otioObject = map[string]any

func otioTime(value, rate float64) otioObject {
	return otioObject{"OTIO_SCHEMA": "RationalTime.1", "value": value, "rate": rate}
}

func otioRange(start, duration, rate float64) otioObject {
	return otioObject{"OTIO_SCHEMA": "TimeRange.1", "start_time": otioTime(start, rate), "duration": otioTime(duration, rate)}
}

func otioItem(schema, name string, sourceRange otioObject) otioObject {
	return otioObject{"OTIO_SCHEMA": schema, "name": name, "source_range": sourceRange,
		"effects": []any{}, "markers": []any{}, "metadata": otioObject{}, "enabled": true, "color": nil}
}

type otioLane struct {
	kind, group string
	end         float64
	items       []otioObject
}

func buildNativeOTIO(p *NativeProject, placements []NativePlacement, rate FrameRate, o NativeExportOptions, sequence string) (otioObject, error) {
	sorted := append([]NativePlacement(nil), placements...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Start < sorted[j].Start })
	lanes := map[string][]*otioLane{}
	fps := rate.FPS()
	for _, v := range sorted {
		if v.Sequence != sequence {
			continue
		}
		record := p.Data.Records[v.Recording]
		group, _ := SourceTrackGroup(record)
		if o.TrackLayout == "folder" {
			group = filepath.Dir(record.Source)
		}
		if v.LayoutBasis == "dedicated_local_sync_tracks" {
			group = fmt.Sprintf("Local sync %d · %s", v.Component, group)
		}
		record = renderedPlacementRecord(record, v)
		target, err := mediaURL(record.Source)
		if err != nil {
			return nil, err
		}
		target = strings.Replace(target, "file://localhost/", "file:///", 1)
		sourceFPS := v.rate.FPS()
		available := sourceFrames(record, v.rate)
		if v.Start < 0 || v.In < 0 || v.Out <= v.In || v.Out > available || sourceFPS <= 0 {
			return nil, fmt.Errorf("%s: invalid source or timeline range for OTIO", record.Name)
		}
		start := float64(v.Start)
		length := float64(v.Out-v.In) / sourceFPS * fps
		for _, kind := range []string{"Video", "Audio"} {
			if (kind == "Video" && record.Video == nil) || (kind == "Audio" && record.Audio == nil) {
				continue
			}
			key := kind + "|" + group
			var lane *otioLane
			for _, candidate := range lanes[key] {
				if candidate.end <= start+1e-7 {
					lane = candidate
					break
				}
			}
			if lane == nil {
				lane = &otioLane{kind: kind, group: group}
				lanes[key] = append(lanes[key], lane)
			}
			if gap := start - lane.end; gap > 1e-7 {
				lane.items = append(lane.items, otioItem("Gap.1", "", otioRange(0, gap, fps)))
			}
			clip := otioItem("Clip.2", record.Name, otioRange(float64(v.In), float64(v.Out-v.In), sourceFPS))
			clip["enabled"] = !v.Disabled
			clip["metadata"] = otioObject{"OpenSync": otioObject{"placement_id": v.ID, "status": v.Status,
				"component": v.Component, "timing_basis": v.TimingBasis, "layout_basis": v.LayoutBasis}}
			clip["active_media_reference_key"] = "DEFAULT_MEDIA"
			clip["media_references"] = otioObject{"DEFAULT_MEDIA": otioObject{"OTIO_SCHEMA": "ExternalReference.1",
				"name": record.Name, "metadata": otioObject{}, "target_url": target,
				"available_range": otioRange(0, float64(available), sourceFPS), "available_image_bounds": nil}}
			lane.items = append(lane.items, clip)
			lane.end = start + length
		}
	}
	keys := make([]string, 0, len(lanes))
	for key := range lanes {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var ordered []*otioLane
	for _, key := range keys {
		ordered = append(ordered, lanes[key]...)
	}
	if !o.KeepTrackOrder {
		for i, j := 0, len(ordered)-1; i < j; i, j = i+1, j-1 {
			ordered[i], ordered[j] = ordered[j], ordered[i]
		}
	}
	tracks := make([]otioObject, 0, len(ordered))
	for _, lane := range ordered {
		track := otioItem("Track.1", fmt.Sprintf("%s %d · %s", lane.kind, len(tracks)+1, lane.group), nil)
		track["kind"], track["children"] = lane.kind, lane.items
		tracks = append(tracks, track)
	}
	name := p.Data.Name
	if sequence == "unresolved" {
		name += " · Unresolved"
	}
	stack := otioItem("Stack.1", "tracks", nil)
	stack["children"] = tracks
	if !o.OmitProjectMarker {
		stack["markers"] = []otioObject{{"OTIO_SCHEMA": "Marker.2", "name": "OpenSync · " + name,
			"marked_range": otioRange(0, 0, fps), "color": "BLUE", "metadata": otioObject{}}}
	}
	return otioObject{"OTIO_SCHEMA": "Timeline.1", "name": name, "global_start_time": otioTime(0, fps),
		"metadata": otioObject{"OpenSync": otioObject{"sequence_fps": rate.String(), "unsynced_policy": o.Unsynced}},
		"tracks":   stack}, nil
}

func exportNativeOTIO(p *NativeProject, placements []NativePlacement, rate FrameRate, o NativeExportOptions) error {
	for _, sequence := range []string{"synced", "unresolved"} {
		name := "OpenSync.otio"
		if sequence == "unresolved" {
			found := false
			for _, v := range placements {
				found = found || v.Sequence == sequence
			}
			if !found {
				continue
			}
			name = "OpenSync-Unresolved.otio"
		}
		timeline, err := buildNativeOTIO(p, placements, rate, o, sequence)
		if err != nil {
			return err
		}
		path := filepath.Join(o.Output, name)
		if err := writeJSON(path, timeline); err != nil {
			return err
		}
		fmt.Printf("EXPORT %s\n", path)
	}
	return nil
}
