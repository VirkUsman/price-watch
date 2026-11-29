package watch_test

import (
	"math/rand"
	"testing"

	"github.com/usmanvirk/price-watch/server/internal/watch"
)

func BenchmarkEvaluate(b *testing.B) {
	w := watchOf(52000, watch.DefaultThreshold())
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = watch.Evaluate(w, eur(48000))
	}
}

func BenchmarkSparkline(b *testing.B) {
	for _, n := range []int{400, 10_000, 100_000} {
		h := randomHistory(rand.New(rand.NewSource(1)), n)
		b.Run(itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				watch.Sparkline(h, 30)
			}
		})
	}
}

func itoa(n int) string {
	switch n {
	case 400:
		return "400pts"
	case 10_000:
		return "10kpts"
	}
	return "100kpts"
}

// The HTTP benchmarks go over a real socket with the default client, so the
// numbers include the kernel and the client, which is what a caller pays.
func BenchmarkHTTPHistory(b *testing.B) {
	srv, _ := liveServer(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		call(b, "GET", srv.URL+"/v1/listings/l1/history", "", "")
	}
}

func BenchmarkHTTPCreateWatch(b *testing.B) {
	srv, _ := liveServer(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		call(b, "POST", srv.URL+"/v1/watches", "p", `{"listing_id":"l1"}`)
	}
}

func BenchmarkHTTPParallelCreateWatch(b *testing.B) {
	srv, _ := liveServer(b)
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			call(b, "POST", srv.URL+"/v1/watches", "p", `{"listing_id":"l1"}`)
		}
	})
}
