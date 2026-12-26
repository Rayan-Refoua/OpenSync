package autosync

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
)

func (r MediaRecord) analysisMap() string {
	return fmt.Sprintf("0:a:%d", r.AnalysisStream)
}

// Only substitute synchronous camera inputs. Keep the primary stream metadata
// for export and source grouping. Missing timestamps cannot prove alignment.
func alignedInput(a, b map[string]any) bool {
	for _, key := range []string{"start_time", "duration", "sample_rate"} {
		x, e := strconv.ParseFloat(fmt.Sprint(a[key]), 64)
		y, f := strconv.ParseFloat(fmt.Sprint(b[key]), 64)
		if e != nil || f != nil || x != y || math.IsInf(x, 0) || (key != "start_time" && x <= 0) {
			return false
		}
	}
	return true
}

var errSignalPresent = errors.New("analysis signal found")

// Stop at the first nonzero primary sample, even after a long quiet intro.
// Alternatives need sustained activity, not just a click or rounding noise.
func streamActive(ctx context.Context, r MediaRecord) (bool, error) {
	// Only the primary needs a full silence check. Limit reads of unused inputs.
	count := int64(-1)
	if r.AnalysisStream != 0 {
		count = 15 * 16000
	}
	err := decodedStream(ctx, r, 0, count, func(rd io.Reader) error {
		buf := make([]byte, 8192)
		active := 0
		for {
			n, err := io.ReadFull(rd, buf)
			if n%2 != 0 {
				return io.ErrUnexpectedEOF
			}
			for i := 0; i < n; i += 2 {
				v := int16(binary.LittleEndian.Uint16(buf[i:]))
				if r.AnalysisStream == 0 && v != 0 {
					return errSignalPresent
				}
				if v > 32 || v < -32 {
					active++
					if active >= 1600 {
						return errSignalPresent
					}
				}
			}
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				return nil
			}
			if err != nil {
				return err
			}
		}
	})
	if errors.Is(err, errSignalPresent) {
		return true, nil
	}
	return false, err
}

func (r *MediaRecord) selectAnalysisInput(ctx context.Context) {
	if r.Video == nil || len(r.AudioStreams) < 2 || r.AnalysisStream != 0 {
		return
	}
	checked := false
	for i := 1; i < len(r.AudioStreams); i++ {
		if !alignedInput(r.Audio, r.AudioStreams[i]) {
			continue
		}
		if !checked {
			if live, err := streamActive(ctx, *r); err != nil || live {
				return
			}
			checked = true
		}
		candidate := *r
		candidate.AnalysisStream = i
		if live, err := streamActive(ctx, candidate); err == nil && live {
			r.AnalysisStream = i
			fmt.Printf("AUDIO %s: silent primary, analyzing %s\n", r.Name, r.analysisMap())
			return
		}
		if ctx.Err() != nil {
			return
		}
	}
}
