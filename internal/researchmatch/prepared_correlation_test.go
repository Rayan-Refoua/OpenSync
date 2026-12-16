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
