package researchmatch

import (
	"math"
	"reflect"
	"testing"
)

func TestSharedReferencePreservesIndependentDots(t *testing.T) {
	queries := [][]float64{{1, 2, -3, 4, 0}, {.9, 1.3, 1.4, -5.7, 2.1}}
	run := ParallelCorrelations(PrepareCorrelationQuery(queries[0]), PrepareCorrelationQuery(queries[1]))
	for _, size := range []int{32, 128, 64, 127, 11, 65535} {
		r := make([]float64, size)
		for i := range r {
			r[i] = math.Sin(float64(i) * .83)
		}
		got, err := run(r)
		if err != nil {
			t.Fatal(err)
		}
		for j, q := range queries {
			want, err := CorrelationDots(r, q)
			if err != nil || !reflect.DeepEqual(got[j], want) {
				t.Fatalf("window %d, reference length %d", j, size)
			}
		}
	}
	invalid := ParallelCorrelations(PrepareCorrelationQuery(queries[0]), PrepareCorrelationQuery(queries[1][:3]))
	if _, err := invalid(queries[0]); err == nil {
		t.Fatal("mismatched window sizes")
	}
}

func TestPairedValidDots(t *testing.T) {
	q := make([]float64, 11781)
	for i := range q {
		q[i] = math.Sin(float64(i) * .451)
	}
	run := PrepareCorrelationQuery(q).PairedValidDots()
	for _, n := range []int{12001, 65536, 131072, 131073} {
		x, y := make([]float64, n), make([]float64, n-1)
		for i := range x {
			x[i] = math.Cos(float64(i) * .451)
		}
		for i := range y {
			y[i] = math.Sin(float64(i) * .192)
		}
		a, b, err := run(x, y)
		if err != nil {
			t.Fatal(err)
		}
		for j, r := range [][]float64{x, y} {
			got := [][]float64{a, b}[j]
			want, err := CorrelationDots(r, q)
			if err != nil {
				t.Fatal(err)
			}
			for i := len(q) - 1; i < len(r); i++ {
				if math.Abs(got[i]-want[i]) > 1e-7 {
					t.Fatalf("size %d channel %d index %d: %g vs %g", n, j, i, got[i], want[i])
				}
			}
		}
	}
}

func TestPreparedCorrelationMatchesOriginalAcrossPaddingChanges(t *testing.T) {
	for _, queryLength := range []int{1, 7, 63, 1023, 2048} {
		query := make([]float64, queryLength)
		for i := range query {
			query[i] = math.Sin(float64(i)*.31) - .2*math.Cos(float64(i)*1.7)
		}
		prepared := PrepareCorrelationQuery(query)
		for _, extra := range []int{0, 1, 103, 4097, 1, 0} {
			reference := make([]float64, queryLength+extra)
			for i := range reference {
				reference[i] = math.Sin(float64(i)*.71) + .4*math.Cos(float64(i)*.13)
			}
			want, err := CorrelationDots(reference, query)
			if err != nil {
				t.Fatal(err)
			}
			got, err := prepared.Dots(reference)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(want, got) {
				t.Fatalf("dot products changed: query=%d reference=%d", queryLength, len(reference))
			}
		}
	}
}
