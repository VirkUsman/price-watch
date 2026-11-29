package watch_test

import (
	"math/rand"
	"testing"
	"time"

	"github.com/usmanvirk/price-watch/server/internal/watch"
)

func randomHistory(r *rand.Rand, n int) []watch.PricePoint {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	out := make([]watch.PricePoint, n)
	for i := range out {
		out[i] = watch.PricePoint{At: base.Add(time.Duration(i) * time.Hour), Price: eur(int64(1000 + r.Intn(90000)))}
	}
	r.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

// TestSparklineProperties runs the reducer over thousands of random
// histories and sizes, and checks the three promises it makes: never more
// than n points, always oldest first, and the lowest price is always kept.
func TestSparklineProperties(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	for trial := 0; trial < 3000; trial++ {
		h := randomHistory(r, 1+r.Intn(400))
		n := 1 + r.Intn(40)
		got := watch.Sparkline(h, n)

		if len(got) > n {
			t.Fatalf("trial %d: %d points for n=%d from %d", trial, len(got), n, len(h))
		}
		for i := 1; i < len(got); i++ {
			if got[i].At.Before(got[i-1].At) {
				t.Fatalf("trial %d: not oldest first", trial)
			}
		}
		low, _ := watch.Lowest(h)
		found := false
		for _, p := range got {
			if p.Price.Cents == low.Price.Cents {
				found = true
			}
		}
		if !found {
			t.Fatalf("trial %d: the lowest price %d was dropped (n=%d, len=%d)", trial, low.Price.Cents, n, len(h))
		}
	}
}

// TestEvaluateAgainstAnIntegerReference compares Evaluate with an
// independent restatement of the rule over random prices and thresholds.
func TestEvaluateAgainstAnIntegerReference(t *testing.T) {
	r := rand.New(rand.NewSource(11))
	for i := 0; i < 20000; i++ {
		was := int64(1 + r.Intn(500000))
		now := int64(r.Intn(520000))
		th := watch.Threshold{Percent: 1 + r.Intn(90), MinCents: int64(r.Intn(5000))}
		w := watchOf(was, th)

		fell := was - now
		want := fell > 0 && fell >= th.MinCents && fell*100/was >= int64(th.Percent)

		d, err := watch.Evaluate(w, eur(now))
		if want != (err == nil) {
			t.Fatalf("was %d now %d %+v: want drop=%v, got err=%v", was, now, th, want, err)
		}
		if err == nil && (d.Cents != fell || int64(d.Percent) != fell*100/was) {
			t.Fatalf("wrong numbers in %+v", d)
		}
	}
}
