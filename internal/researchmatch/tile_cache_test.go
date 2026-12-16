package researchmatch

import (
	"reflect"
	"sync"
	"testing"
)

func TestSharedReferenceSpectrumIsolation(t *testing.T) {
	r := make([]float32, 256)
	for i := range r {
		r[i] = float32(i%37) - 17
	}
	cache := NewSpectrumCache(256*16 + 256)
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			x := r[i%2 : 200+i%3]
			q := []float64{float64(i), -1, 2, -4}
			dense := make([]float64, len(x))
			for j, v := range x {
				dense[j] = float64(v)
			}
			want, err := CorrelationDots(dense, q)
			got, e := cache.EnvelopeDots(x, q)
			if err != nil || e != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("tile %d changed", i)
			}
		}(i)
	}
	wg.Wait()
	if len(cache.entries) != 1 || cache.remaining != 0 {
		t.Fatal("unbounded cache")
	}
}
