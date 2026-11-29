package researchmatch

import (
	"math/cmplx"
	"sync"

	"opensync/internal/dsp"
)

// CorrelationQuery belongs to one measurement. Its query transform can be
// reused for several reference positions. It is not shared between workers or
// persisted. One padded query transform and its reference scratch buffer are
// retained. Returned dot products have independent storage.
type CorrelationQuery struct {
	query    []float64
	spectrum []complex128
	scratch  []complex128
}

func PrepareCorrelationQuery(query []float64) *CorrelationQuery {
	return &CorrelationQuery{query: query}
}

// ParallelDots shares immutable query transforms across workers. Each call
// owns its reference FFT buffer, so different reference tiles can run concurrently.
func (q *CorrelationQuery) ParallelDots() func([]float64) ([]float64, error) {
	var lock sync.Mutex
	spectra := make(map[int][]complex128)
	return func(reference []float64) ([]float64, error) {
		size, err := nextPow2(len(reference) + len(q.query) - 1)
		if err != nil {
			return nil, err
		}
		lock.Lock()
		spectrum := spectra[size]
		if spectrum == nil {
			spectrum, err = querySpectrum(q.query, size)
			if err == nil {
				spectra[size] = spectrum
			}
		}
		lock.Unlock()
		if err != nil {
			return nil, err
		}
		return correlationDots(reference, spectrum, make([]complex128, size), len(q.query))
	}
}

func (q *CorrelationQuery) Dots(reference []float64) ([]float64, error) {
	size, err := nextPow2(len(reference) + len(q.query) - 1)
	if err != nil {
		return nil, err
	}
	if len(q.spectrum) != size {
		q.spectrum, err = querySpectrum(q.query, size)
		if err != nil {
			return nil, err
		}
	}
	if len(q.scratch) != size {
		q.scratch = make([]complex128, size)
	}
	return correlationDots(reference, q.spectrum, q.scratch, len(q.query))
}

func querySpectrum(query []float64, size int) ([]complex128, error) {
	spectrum := make([]complex128, size)
	for i := range query {
		spectrum[i] = complex(query[len(query)-1-i], 0)
	}
	if err := dsp.FFT(spectrum); err != nil {
		return nil, err
	}
	return spectrum, nil
}

func correlationDots(reference []float64, spectrum, a []complex128, queryLength int) ([]float64, error) {
	for i, x := range reference {
		a[i] = complex(x, 0)
	}
	clear(a[len(reference):])
	if err := dsp.FFT(a); err != nil {
		return nil, err
	}
	for i := range a {
		a[i] *= spectrum[i]
		a[i] = cmplx.Conj(a[i])
	}
	if err := dsp.FFT(a); err != nil {
		return nil, err
	}
	out := make([]float64, len(reference)+queryLength-1)
	for i := range out {
		out[i] = real(cmplx.Conj(a[i])) / float64(len(a))
	}
	return out, nil
}
