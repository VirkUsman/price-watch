package watch_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/usmanvirk/price-watch/server/internal/watch"
)

func eur(cents int64) watch.Money { return watch.Money{Cents: cents, Currency: "EUR"} }

func watchOf(at int64, t watch.Threshold) watch.Watch {
	return watch.Watch{
		ID: "w1", PersonID: "p1", ListingID: "l1",
		PriceAtWatch: eur(at), Threshold: t,
	}
}

func TestADropHasToClearBothTheThresholds(t *testing.T) {
	// 5% and 5 euros. A percentage alone sends a notification about 40
	// cents off a phone case; an absolute alone sends nothing about 30
	// euros off a laptop.
	th := watch.Threshold{Percent: 5, MinCents: 500}

	cases := []struct {
		name     string
		from, to int64
		notify   bool
	}{
		{"clears both", 50000, 45000, true},
		{"exactly on both", 10000, 9500, true},
		{"big percentage, small money", 400, 300, false},
		{"big money, small percentage", 200000, 195000, false},
		{"a rise", 10000, 12000, false},
		{"no change", 10000, 10000, false},
		{"one cent under the money floor", 10000, 9501, false},
		{"one percent under", 10000, 9600, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			drop, err := watch.Evaluate(watchOf(c.from, th), eur(c.to))
			if c.notify {
				if err != nil {
					t.Fatalf("%d to %d produced no notification: %v", c.from, c.to, err)
				}
				if drop.Cents != c.from-c.to {
					t.Fatalf("the saving is %d, want %d", drop.Cents, c.from-c.to)
				}
			} else if !errors.Is(err, watch.ErrNotADrop) {
				t.Fatalf("%d to %d produced a notification", c.from, c.to)
			}
		})
	}
}

// TestThePercentageNeverOverstatesTheSaving. A notification claiming 6%
// off when it is 5.9% is a small lie that a customer can check.
func TestThePercentageNeverOverstatesTheSaving(t *testing.T) {
	th := watch.Threshold{Percent: 1, MinCents: 1}
	for from := int64(100); from < 100000; from += 997 {
		for _, pct := range []int64{3, 7, 11, 23} {
			to := from - (from * pct / 100)
			if to <= 0 {
				continue
			}
			drop, err := watch.Evaluate(watchOf(from, th), eur(to))
			if err != nil {
				continue
			}
			actual := float64(from-to) / float64(from) * 100
			if float64(drop.Percent) > actual+0.0001 {
				t.Fatalf("%d to %d reported as %d%%, which is more than the real %.4f%%",
					from, to, drop.Percent, actual)
			}
		}
	}
}

// TestCurrenciesAreNotCompared. Converting needs a rate, a rate needs a
// source and a time, and comparing without one produces notifications
// that are simply wrong.
func TestCurrenciesAreNotCompared(t *testing.T) {
	w := watchOf(50000, watch.DefaultThreshold())
	_, err := watch.Evaluate(w, watch.Money{Cents: 40000, Currency: "USD"})
	if !errors.Is(err, watch.ErrCurrencyMismatch) {
		t.Fatalf("a euro watch was compared against dollars: %v", err)
	}
}

func TestThresholdValidation(t *testing.T) {
	if err := watch.DefaultThreshold().Valid(); err != nil {
		t.Fatalf("the default threshold is invalid: %v", err)
	}
	for _, bad := range []watch.Threshold{
		{Percent: 0, MinCents: 100},
		{Percent: 91, MinCents: 100},
		{Percent: -5, MinCents: 100},
		{Percent: 5, MinCents: -1},
	} {
		if err := bad.Valid(); err == nil {
			t.Errorf("%+v was accepted", bad)
		}
	}
}

func points(cents ...int64) []watch.PricePoint {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	out := make([]watch.PricePoint, 0, len(cents))
	for i, c := range cents {
		out = append(out, watch.PricePoint{At: base.AddDate(0, 0, i), Price: eur(c)})
	}
	return out
}

func TestLowest(t *testing.T) {
	low, ok := watch.Lowest(points(500, 300, 400))
	if !ok || low.Price.Cents != 300 {
		t.Fatalf("lowest is %+v", low)
	}
	if _, ok := watch.Lowest(nil); ok {
		t.Fatal("an empty history had a lowest point")
	}
}

func TestSortedDoesNotDependOnRowOrder(t *testing.T) {
	h := points(100, 200, 300)
	shuffled := []watch.PricePoint{h[2], h[0], h[1]}
	got := watch.Sorted(shuffled)
	for i := range got {
		if !got[i].At.Equal(h[i].At) {
			t.Fatalf("position %d is %s, want %s", i, got[i].At, h[i].At)
		}
	}
}

// TestSparklineKeepsTheLowestPoint is the reason it is not every nth
// point. The lowest price is the one thing the customer is looking at.
func TestSparklineKeepsTheLowestPoint(t *testing.T) {
	cents := make([]int64, 0, 100)
	for i := 0; i < 100; i++ {
		cents = append(cents, int64(50000-i*10))
	}
	cents[37] = 1000 // the lowest, in a position every nth would skip
	h := points(cents...)

	reduced := watch.Sparkline(h, 10)
	if len(reduced) > 10 {
		t.Fatalf("%d points, want at most 10", len(reduced))
	}

	var found bool
	for _, p := range reduced {
		if p.Price.Cents == 1000 {
			found = true
		}
	}
	if !found {
		t.Fatal("the lowest price was dropped from the sparkline")
	}
	// And the ends, so the chart starts and finishes where the data does.
	if reduced[0].Price.Cents != h[0].Price.Cents {
		t.Fatal("the first point is missing")
	}
	if reduced[len(reduced)-1].Price.Cents != h[len(h)-1].Price.Cents {
		t.Fatal("the last point is missing")
	}
}

func TestSparklineEdges(t *testing.T) {
	if got := watch.Sparkline(nil, 10); got != nil {
		t.Fatalf("an empty history reduced to %v", got)
	}
	short := points(1, 2, 3)
	if got := watch.Sparkline(short, 10); len(got) != 3 {
		t.Fatalf("a short history was changed: %d points", len(got))
	}
	if got := watch.Sparkline(short, 0); got != nil {
		t.Fatalf("asking for zero points gave %v", got)
	}
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func server(t *testing.T) (*http.ServeMux, *watch.MemoryStore) {
	t.Helper()
	store := watch.NewMemoryStore()
	base := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	for i, c := range []int64{52000, 51000, 49000, 48000} {
		store.RecordPrice("l1", base.AddDate(0, 0, i), eur(c))
	}

	n := 0
	h := &watch.Handler{
		Store: store, Log: quiet(),
		Now:   func() time.Time { return base },
		NewID: func() string { n++; return fmt.Sprintf("w%d", n) },
	}
	return h.Routes(), store
}

func do(t *testing.T, mux *http.ServeMux, method, path, person, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if person != "" {
		req.Header.Set("X-Person-Id", person)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestCreateAndListAWatch(t *testing.T) {
	mux, _ := server(t)

	rec := do(t, mux, "POST", "/v1/watches", "p1", `{"listing_id":"l1"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var created watch.Watch
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	// The price at the moment of watching, which is what a drop is
	// measured against.
	if created.PriceAtWatch.Cents != 48000 {
		t.Fatalf("recorded %d as the price at watch", created.PriceAtWatch.Cents)
	}
	if created.Threshold != watch.DefaultThreshold() {
		t.Fatalf("threshold is %+v", created.Threshold)
	}

	rec = do(t, mux, "GET", "/v1/watches", "p1", "")
	var list watch.WatchListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Watches) != 1 {
		t.Fatalf("%d watches", len(list.Watches))
	}
}

// TestAnEmptyListIsAnArray. A nil slice encodes as null, and the app's
// map over it fails on exactly the case a new customer sees.
func TestAnEmptyListIsAnArrayNotNull(t *testing.T) {
	mux, _ := server(t)
	rec := do(t, mux, "GET", "/v1/watches", "nobody", "")

	if !bytes.Contains(rec.Body.Bytes(), []byte(`"watches":[]`)) {
		t.Fatalf("an empty list encodes as %s", rec.Body)
	}
}

func TestOnePersonCannotDeleteAnother(t *testing.T) {
	mux, _ := server(t)
	rec := do(t, mux, "POST", "/v1/watches", "p1", `{"listing_id":"l1"}`)
	var created watch.Watch
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	// p2 deleting p1's watch succeeds as a no-op rather than deleting it.
	do(t, mux, "DELETE", "/v1/watches/"+created.ID, "p2", "")

	rec = do(t, mux, "GET", "/v1/watches", "p1", "")
	var list watch.WatchListResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Watches) != 1 {
		t.Fatal("somebody else deleted this person's watch by guessing an id")
	}
}

func TestDeletingSomethingAlreadyGoneSucceeds(t *testing.T) {
	mux, _ := server(t)
	// An app that retried a delete should not be told it failed.
	if rec := do(t, mux, "DELETE", "/v1/watches/never-existed", "p1", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("status %d, want 204", rec.Code)
	}
}

func TestRequestValidation(t *testing.T) {
	mux, _ := server(t)

	for _, c := range []struct {
		name, body string
		want       int
	}{
		{"no listing", `{}`, http.StatusBadRequest},
		{"malformed", `{`, http.StatusBadRequest},
		{"unknown field", `{"listing_id":"l1","colour":"red"}`, http.StatusBadRequest},
		{"unknown listing", `{"listing_id":"nope"}`, http.StatusNotFound},
		{"bad threshold", `{"listing_id":"l1","threshold":{"percent":0,"min_cents":0}}`, http.StatusBadRequest},
		{"threshold over 90", `{"listing_id":"l1","threshold":{"percent":95,"min_cents":0}}`, http.StatusBadRequest},
	} {
		t.Run(c.name, func(t *testing.T) {
			if rec := do(t, mux, "POST", "/v1/watches", "p1", c.body); rec.Code != c.want {
				t.Fatalf("status %d, want %d: %s", rec.Code, c.want, rec.Body)
			}
		})
	}
}

func TestUnauthenticated(t *testing.T) {
	mux, _ := server(t)
	for _, c := range [][2]string{{"GET", "/v1/watches"}, {"POST", "/v1/watches"}} {
		if rec := do(t, mux, c[0], c[1], "", `{"listing_id":"l1"}`); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s is %d, want 401", c[0], c[1], rec.Code)
		}
	}
}

func TestHistory(t *testing.T) {
	mux, _ := server(t)
	rec := do(t, mux, "GET", "/v1/listings/l1/history", "p1", "")
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	var got watch.HistoryResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Points) != 4 {
		t.Fatalf("%d points", len(got.Points))
	}
	if got.Lowest == nil || got.Lowest.Price.Cents != 48000 {
		t.Fatalf("lowest is %+v", got.Lowest)
	}

	if rec := do(t, mux, "GET", "/v1/listings/unknown/history", "p1", ""); rec.Code != 404 {
		t.Fatalf("an unknown listing is %d, want 404", rec.Code)
	}
}

// TestTheGeneratedContractIsCurrent. The app's types are generated from
// these structs, and a generated file that is stale is worse than none,
// because it typechecks.
func TestTheGeneratedContractIsCurrent(t *testing.T) {
	generated := watch.TypeScript()

	path := filepath.Join("..", "..", "..", "app", "src", "contract.ts")
	committed, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v. Run: go run ./server/cmd/contract > app/src/contract.ts", err)
	}
	if string(committed) != generated {
		t.Fatalf("the committed contract does not match the Go types.\n" +
			"Run: go run ./server/cmd/contract > app/src/contract.ts")
	}
}

// TestEveryResponseTypeIsInTheContract. A response shape the generator
// does not know about is one the app has to hand write, which is the
// drift this is all meant to prevent.
func TestEveryResponseTypeIsInTheContract(t *testing.T) {
	ts := watch.TypeScript()
	for _, name := range []string{
		"Money", "Threshold", "Watch", "PricePoint", "Drop",
		"CreateWatchRequest", "WatchListResponse", "HistoryResponse", "ErrorResponse",
	} {
		if !strings.Contains(ts, "export interface "+name+" {") {
			t.Errorf("%s is not in the generated contract", name)
		}
	}
}

// TestAPointerBecomesNullable. A *time.Time encodes as null, and a
// TypeScript string would let the app read .length on it.
func TestAPointerBecomesNullable(t *testing.T) {
	ts := watch.TypeScript()
	if !strings.Contains(ts, "notified_at: string | null;") {
		t.Fatalf("notified_at is not nullable in the contract:\n%s", ts)
	}
	// A slice can be nil too, which also encodes as null.
	if !strings.Contains(ts, "watches: Watch[] | null;") {
		t.Fatalf("a slice is not nullable in the contract:\n%s", ts)
	}
}

func TestFieldNames(t *testing.T) {
	got := watch.FieldNames(watch.Money{})
	if len(got) != 2 || got[0] != "cents" || got[1] != "currency" {
		t.Fatalf("field names are %v", got)
	}
}
