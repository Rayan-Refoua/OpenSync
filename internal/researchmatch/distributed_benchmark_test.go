package researchmatch

import (
	"crypto/sha256"
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkDistributedReferenceSections(b *testing.B) {
	root := b.TempDir()
	random := rand.New(rand.NewSource(2306))
	ref, query := make([][]float64, 5), make([][]float64, 5)
	for band := range ref {
		ref[band] = make([]float64, 48000)
		for i := range ref[band] {
			ref[band][i] = random.NormFloat64()
		}
		query[band] = ref[band][19000:22000]
	}
	r := featureFixture(b, filepath.Join(root, "reference"), 1, ref)
	q := featureFixture(b, filepath.Join(root, "query"), 1, query)
	defer r.Close()
	defer q.Close()
	benchmarkDistributed(b, r, q)
}

func BenchmarkDistributedRealPair(b *testing.B) {
	refPath, queryPath := os.Getenv("OPENSYNC_BENCH_REFERENCE"), os.Getenv("OPENSYNC_BENCH_QUERY")
	if refPath == "" || queryPath == "" {
		b.Skip("set OPENSYNC_BENCH_REFERENCE and OPENSYNC_BENCH_QUERY to prepared distributed features")
	}
	ref, err := OpenDistributed(refPath)
	if err != nil {
		b.Fatal(err)
	}
	defer ref.Close()
	query, err := OpenDistributed(queryPath)
	if err != nil {
		b.Fatal(err)
	}
	defer query.Close()
	benchmarkDistributed(b, ref, query)
}

func benchmarkDistributed(b *testing.B, r, q *DistributedFile) {
	b.Helper()
	b.ReportAllocs()
	b.ResetTimer()
	var result DistributedResult
	for i := 0; i < b.N; i++ {
		var err error
		result, err = SearchDistributed(r, q, -1, -1)
		if err != nil {
			b.Fatal(err)
		}
	}
	b.StopTimer()
	serialized, err := json.Marshal(result)
	if err != nil {
		b.Fatal(err)
	}
	b.Logf("candidate report SHA-256 %x", sha256.Sum256(serialized))
	if len(result.Peaks) > 0 {
		b.Logf("leading candidate %+v", result.Peaks[0])
	}
}
