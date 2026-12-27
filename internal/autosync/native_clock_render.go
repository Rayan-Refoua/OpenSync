package autosync

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
)

const clockRadius = 16
const clockPhases = 1024

// Clock correction is a change in sampling time. A tempo filter can consume
// the entire source at its original speed for small rates and pad the end.
// Use the original tempo path for large, deliberate speed changes.
func clockOnly(points []TimePoint) bool {
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		rate := (b[1] - a[1]) / (b[0] - a[0])
		if math.Abs(rate-1) > .002 {
			return false
		}
	}
	return true
}

// A normalized Blackman-windowed sinc bank keeps a common fractional sample
// position across all channels. The small cutoff margin allows for downsampling.
func clockKernels() [clockPhases][2 * clockRadius]float64 {
	var bank [clockPhases][2 * clockRadius]float64
	for phase := range bank {
		sum := 0.
		for i := range bank[phase] {
			x := float64(i-clockRadius+1) - float64(phase)/clockPhases
			window := .42 + .5*math.Cos(math.Pi*x/clockRadius) + .08*math.Cos(2*math.Pi*x/clockRadius)
			sinc := .998
			if x != 0 {
				sinc = math.Sin(math.Pi*.998*x) / (math.Pi * x)
			}
			bank[phase][i] = sinc * window
			sum += bank[phase][i]
		}
		for i := range bank[phase] {
			bank[phase][i] /= sum
		}
	}
	return bank
}

func renderClock(ctx context.Context, source string, output *os.File, points []TimePoint, sr, channels int, total int64) error {
	path := filepath.Join(filepath.Dir(output.Name()), "source.s32")
	if err := runMediaTool(ctx, "ffmpeg", "-nostdin", "-v", "error", "-y", "-threads", "1", "-i", source, "-map", "0:a:0", "-ar", fmt.Sprint(sr), "-ac", fmt.Sprint(channels), "-c:a", "pcm_s32le", "-f", "s32le", path); err != nil {
		return err
	}
	input, err := os.Open(path)
	if err != nil {
		return err
	}
	defer input.Close()
	st, err := input.Stat()
	if err != nil {
		return err
	}
	frameBytes := int64(channels * 4)
	frames := st.Size() / frameBytes
	if frames == 0 || st.Size()%frameBytes != 0 {
		return fmt.Errorf("invalid decoded audio length")
	}
	inverse := InverseMapping(points)
	origin := MapTime(points, 0)
	position := func(i int64) float64 {
		return MapTime(inverse, origin+float64(i)/float64(sr)) * float64(sr)
	}
	if position(0) < -0.5 || math.Abs(position(total)-float64(frames)) > float64(sr)*.01+1 {
		return fmt.Errorf("decoded audio differs from mapped duration")
	}
	bank := clockKernels()
	const block = 8192
	out := make([]byte, block*frameBytes)
	for first := int64(0); first < total; first += block {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := min(first+block, total)
		left := max(int64(0), int64(math.Floor(position(first)))-clockRadius)
		right := min(frames, int64(math.Ceil(position(end)))+clockRadius+1)
		if left >= right {
			return fmt.Errorf("empty audio block")
		}
		data := make([]byte, (right-left)*frameBytes)
		if _, err = input.ReadAt(data, left*frameBytes); err != nil {
			return err
		}
		for i := first; i < end; i++ {
			// Quantize only the fractional phase, never the running clock.
			index := roundFrame(position(i) * clockPhases)
			center, phase := index/clockPhases, index%clockPhases
			for ch := int64(0); ch < int64(channels); ch++ {
				value := 0.
				for j, w := range bank[phase] {
					sample := max(int64(0), min(frames-1, center+int64(j)-clockRadius+1))
					at := (sample-left)*frameBytes + ch*4
					value += w * float64(int32(binary.LittleEndian.Uint32(data[at:])))
				}
				at := (i-first)*frameBytes + ch*4
				value = math.Max(math.Min(math.RoundToEven(value), math.MaxInt32), math.MinInt32)
				binary.LittleEndian.PutUint32(out[at:], uint32(int32(value)))
			}
		}
		n, err := output.Write(out[:(end-first)*frameBytes])
		if err != nil {
			return err
		}
		if int64(n) != (end-first)*frameBytes {
			return io.ErrShortWrite
		}
	}
	return nil
}
