package researchmatch

import (
	"sync"

	"opensync/internal/dsp"
)

// SpectrumCache is scoped to one immutable input set. Slice address and
// length identify the exact interval, including the tile's right overlap.
// The cache never holds the mutex during transforms or waits on other tiles.
type SpectrumCache struct {
	mu        sync.Mutex
	fifo      []spectrumKey
	limit     int
	remaining int
	entries   map[spectrumKey]func() ([]complex128, error)
}
type spectrumKey struct {
	first        any
	length, size int
}

func NewSpectrumCache(bytes int) *SpectrumCache {
	return &SpectrumCache{limit: bytes, remaining: bytes, entries: make(map[spectrumKey]func() ([]complex128, error))}
}
func (c *SpectrumCache) load(key spectrumKey, build func() ([]complex128, error)) ([]complex128, error) {
	if c == nil {
		return build()
	}
	c.mu.Lock()
	run := c.entries[key]
	if run == nil && key.size*16+256 <= c.limit {
		for key.size*16+256 > c.remaining {
			old := c.fifo[0]
			delete(c.entries, old)
			c.fifo[0] = spectrumKey{}
			c.fifo = c.fifo[1:]
			c.remaining += old.size*16 + 256
		}
		c.remaining -= key.size*16 + 256
		c.fifo = append(c.fifo, key)
		run = sync.OnceValues(build)
		c.entries[key] = run
	}
	c.mu.Unlock()
	if run == nil {
		return build()
	}
	return run()
}

// EnvelopeDots shares one reference FFT across different query windows.
func (c *SpectrumCache) EnvelopeDots(r []float32, q []float64) ([]float64, error) {
	if len(r) == 0 || len(q) == 0 {
		return nil, dsp.ErrFFTSize
	}
	size, err := nextPow2(len(r) + len(q) - 1)
	if err != nil {
		return nil, err
	}
	ref, err := c.load(spectrumKey{&r[0], len(r), size}, func() ([]complex128, error) {
		a := make([]complex128, size)
		for i, v := range r {
			a[i] = complex(float64(v), 0)
		}
		return a, dsp.FFT(a)
	})
	if err != nil {
		return nil, err
	}
	b, err := querySpectrum(q, size)
	if err != nil {
		return nil, err
	}
	return inverseProduct(ref, b, b, len(r)+len(q)-1)
}
