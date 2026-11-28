package accelerator

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"

	"opensync/internal/autosync"
)

type ReviewRow struct {
	Query       string   `json:"query"`
	Reference   string   `json:"reference"`
	SavedOffset float64  `json:"savedOffset"`
	BestOffset  *int     `json:"bestOffset"`
	SavedScore  *float64 `json:"savedScore"`
	RivalOffset *int     `json:"rivalOffset"`
	RivalScore  *float64 `json:"rivalScore"`
}

type proposal struct {
	Recording, Reference int
	Offset               float64 `json:"proposed_pair_offset_seconds"`
}

// Review compares displayed placements with other offsets, leaving the project read-only.
func Review(ctx context.Context, filename string) ([]ReviewRow, error) {
	status, err := Current()
	if err != nil {
		return nil, err
	}
	if !status.Installed {
		return nil, fmt.Errorf("install the optional accelerator first")
	}
	project, err := autosync.LoadNativeProject(filename)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Graph struct {
			Placements []proposal `json:"provisional_placements"`
		} `json:"graph"`
	}
	if err := json.Unmarshal(project.Payload, &payload); err != nil {
		return nil, err
	}
	placements := payload.Graph.Placements
	rows := make([]ReviewRow, 0, len(placements))
	if len(placements) == 0 {
		return rows, nil
	}
	ffmpeg, err := autosync.FFmpegPath()
	if err != nil {
		return nil, err
	}
	scratch, err := os.MkdirTemp("", "opensync-accelerator-review-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(scratch)
	type input struct {
		Path, Output string
		Hop          int
	}
	records := project.Data.Records
	files := map[int]string{}
	var inputs []input
	for _, p := range placements {
		for _, i := range []int{p.Reference, p.Recording} {
			if i < 0 || i >= len(records) {
				return nil, fmt.Errorf("saved proposal references a missing recording")
			}
			if files[i] == "" {
				files[i] = filepath.Join(scratch, fmt.Sprintf("%d.f32", i))
				inputs = append(inputs, input{Path: records[i].Source, Output: files[i], Hop: 1})
			}
		}
	}
	data, err := json.Marshal(inputs)
	if err != nil {
		return nil, err
	}
	manifest := filepath.Join(scratch, "inputs.json")
	if err := os.WriteFile(manifest, data, 0600); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, filepath.Join(status.Folder, "opensync-neural.exe"),
		"-runtime", filepath.Join(status.Folder, "onnxruntime.dll"),
		"-model", filepath.Join(status.Folder, "fingerprint.onnx"), "-inputs", manifest,
		"-stream-ffmpeg", ffmpeg, "-dml-adapter", "0")
	hideWindow(cmd)
	if _, err := cmd.Output(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if failure, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("accelerator review: %w: %s", err, failure.Stderr)
		}
		return nil, fmt.Errorf("accelerator review: %w", err)
	}
	indexes := make(map[int][][128]float32, len(files))
	for i, path := range files {
		flat, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		const embeddingBytes = 128 * 4
		if len(flat)%embeddingBytes != 0 {
			return nil, fmt.Errorf("invalid embedding output from %s", records[i].Name)
		}
		embeddings := make([][128]float32, len(flat)/embeddingBytes)
		if err := binary.Read(bytes.NewReader(flat), binary.LittleEndian, embeddings); err != nil {
			return nil, err
		}
		indexes[i] = embeddings
	}
	for _, p := range placements {
		row := ReviewRow{Query: records[p.Recording].Name, Reference: records[p.Reference].Name, SavedOffset: p.Offset}
		if err := score(ctx, indexes[p.Reference], indexes[p.Recording], &row); err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func score(ctx context.Context, ref, query [][128]float32, row *ReviewRow) error {
	n := min(48, len(query))
	if n < 4 || len(ref) < 4 {
		return nil
	}
	count := min(12, max(4, n/4))
	// Keep the best few windows at a shared time shift, including partial overlap.
	similarity := make([][]float32, n)
	for k := range similarity {
		if err := ctx.Err(); err != nil {
			return err
		}
		q := query[k*(len(query)-1)/(n-1)]
		row := make([]float32, len(ref))
		for r := range ref {
			var dot float32
			for i := range q {
				dot += q[i] * ref[r][i]
			}
			row[r] = dot
		}
		similarity[k] = row
	}
	best, saved, rival := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for shift := -len(query) + 4; shift <= len(ref)-4; shift++ {
		var strongest [12]float32
		seen := 0
		for k, values := range similarity {
			r := shift + k*(len(query)-1)/(n-1)
			if r < 0 || r >= len(ref) {
				continue
			}
			v := values[r]
			i := min(seen, count-1)
			if seen < count || v > strongest[i] {
				for i > 0 && v > strongest[i-1] {
					strongest[i] = strongest[i-1]
					i--
				}
				strongest[i] = v
			}
			seen++
		}
		if seen < count {
			continue
		}
		var sum float64
		for _, v := range strongest[:count] {
			sum += float64(v)
		}
		value := sum / float64(count)
		if value > best {
			best = value
			offset := shift
			row.BestOffset = &offset
		}
		delta := math.Abs(float64(shift) - row.SavedOffset)
		if delta <= 1 && value > saved {
			saved = value
		}
		if delta > 3 && value > rival {
			rival = value
			offset := shift
			row.RivalOffset = &offset
		}
	}
	if !math.IsInf(saved, -1) {
		row.SavedScore = &saved
	}
	if !math.IsInf(rival, -1) {
		row.RivalScore = &rival
	}
	return ctx.Err()
}
