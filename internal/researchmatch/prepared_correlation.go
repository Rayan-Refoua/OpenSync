package researchmatch

import (
	"errors"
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

// PairedValidDots folds two real references into one complex convolution.
// Only indices [len(query)-1,len(reference)) are valid: circular wrap lands
// entirely before that interval. Each reference may differ in length.
func (q *CorrelationQuery) PairedValidDots() func(x, y []float64) ([]float64, []float64, error) {
	var mu sync.Mutex
	spectra := map[int][]complex128{}
	return func(x, y []float64) ([]float64, []float64, error) {
		size, err := nextPow2(max(len(x), len(y), len(q.query)))
		if err != nil {
			return nil, nil, err
		}
		mu.Lock()
		s := spectra[size]
		if s == nil {
			s, err = querySpectrum(q.query, size)
			if err == nil {
				spectra[size] = s
			}
		}
		mu.Unlock()
		if err != nil {
			return nil, nil, err
		}
		z := make([]complex128, size)
		for i, v := range x {
			z[i] = complex(v, 0)
		}
		for i, v := range y {
			z[i] = complex(real(z[i]), v)
		}
		if err = dsp.FFT(z); err != nil {
			return nil, nil, err
		}
		for i, v := range z {
			z[i] = cmplx.Conj(v * s[i])
		}
		if err = dsp.FFT(z); err != nil {
			return nil, nil, err
		}
		a, b := make([]float64, len(x)), make([]float64, len(y))
		scale := 1 / float64(size)
		for i := range a {
			a[i] = real(z[i]) * scale
		}
		for i := range b {
			b[i] = -imag(z[i]) * scale
		}
		return a, b, nil
	}
}

// ParallelDots shares immutable query transforms across workers.
func (q *CorrelationQuery) ParallelDots() func([]float64) ([]float64, error) {
	run := ParallelCorrelations(q)
	return func(reference []float64) ([]float64, error) {
		rows, err := run(reference)
		if err != nil {
			return nil, err
		}
		return rows[0], nil
	}
}

// ParallelCorrelations uses the same reference transform for equal-length
// query windows. Each retains its own spectrum, inverse and scores.
func ParallelCorrelations(queries ...*CorrelationQuery) func([]float64) ([][]float64, error) {
	var lock sync.Mutex
	spectra := make(map[int][][]complex128)
	prepare := func(size int) ([][]complex128, error) {
		lock.Lock()
		defer lock.Unlock()
		if existing := spectra[size]; existing != nil {
			return existing, nil
		}
		rows := make([][]complex128, len(queries))
		for j, q := range queries {
			if len(q.query) != len(queries[0].query) {
				return nil, errors.New("correlation windows must have equal lengths")
			}
			row, err := querySpectrum(q.query, size)
			if err != nil {
				return nil, err
			}
			rows[j] = row
		}
		spectra[size] = rows
		return rows, nil
	}
	return func(reference []float64) ([][]float64, error) {
		if len(queries) == 0 {
			return nil, nil
		}
		length := len(reference) + len(queries[0].query) - 1
		size, err := nextPow2(length)
		if err != nil {
			return nil, err
		}
		rows, err := prepare(size)
		if err != nil {
			return nil, err
		}
		ref := make([]complex128, size)
		for i, v := range reference {
			ref[i] = complex(v, 0)
		}
		if err := dsp.FFT(ref); err != nil {
			return nil, err
		}
		result := make([][]float64, len(rows))
		work := ref
		if len(rows) > 1 {
			work = make([]complex128, size)
		}
		for j, row := range rows {
			if j == len(rows)-1 {
				work = ref
			}
			result[j], err = inverseProduct(ref, row, work, length)
			if err != nil {
				return nil, err
			}
		}
		return result, nil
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
	return inverseProduct(a, spectrum, a, len(reference)+queryLength-1)
}

func inverseProduct(ref, spectrum, a []complex128, length int) ([]float64, error) {
	for i := range a {
		a[i] = cmplx.Conj(ref[i] * spectrum[i])
	}
	if err := dsp.FFT(a); err != nil {
		return nil, err
	}
	out := make([]float64, length)
	for i := range out {
		out[i] = real(cmplx.Conj(a[i])) / float64(len(a))
	}
	return out, nil
}
