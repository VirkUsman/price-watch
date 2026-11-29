// Package watch is the price watch feature: the part a customer taps, and
// the part that decides whether a price has moved enough to tell them.
//
// There is one of these and three clients: a native app, a web page, and
// the service that sends the notifications. The types in this file are the
// contract all three work from, and contract.go turns them into
// TypeScript so that the two halves cannot drift.
package watch

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

// Money is cents and a currency, never a float.
//
// A price is not a real number. 0.1 + 0.2 is not 0.3 in binary floating
// point, and the place that shows up is a basket total that is a cent out
// for one customer in a thousand with no way to reproduce it.
type Money struct {
	Cents    int64  `json:"cents"`
	Currency string `json:"currency"`
}

func (m Money) Valid() bool { return m.Cents >= 0 && len(m.Currency) == 3 }

func (m Money) String() string {
	return fmt.Sprintf("%s %d.%02d", m.Currency, m.Cents/100, m.Cents%100)
}

// Watch is one person watching one listing.
type Watch struct {
	ID        string `json:"id"`
	PersonID  string `json:"person_id"`
	ListingID string `json:"listing_id"`
	// PriceAtWatch is what it cost when they started watching, which is
	// the number a drop is measured against. Measuring against the
	// current price would mean a slow slide never triggers anything.
	PriceAtWatch Money      `json:"price_at_watch"`
	Threshold    Threshold  `json:"threshold"`
	CreatedAt    time.Time  `json:"created_at"`
	NotifiedAt   *time.Time `json:"notified_at"`
}

// Threshold is how far a price has to move before it is worth a
// notification.
//
// Both a percentage and an absolute floor, and a drop has to clear both.
// A percentage alone sends a notification about 40 cents off a phone case;
// an absolute alone sends nothing about 30 euros off a laptop. The pair is
// the only version that behaves on a catalogue spanning both.
type Threshold struct {
	Percent  int   `json:"percent"`
	MinCents int64 `json:"min_cents"`
}

// DefaultThreshold is 5% and 5 euros.
func DefaultThreshold() Threshold { return Threshold{Percent: 5, MinCents: 500} }

func (t Threshold) Valid() error {
	switch {
	case t.Percent < 1 || t.Percent > 90:
		return fmt.Errorf("percent is %d, which is outside 1 to 90", t.Percent)
	case t.MinCents < 0:
		return errors.New("minimum is negative")
	}
	return nil
}

// PricePoint is one observation.
type PricePoint struct {
	At    time.Time `json:"at"`
	Price Money     `json:"price"`
}

// Drop is a price movement worth telling somebody about.
type Drop struct {
	WatchID   string `json:"watch_id"`
	ListingID string `json:"listing_id"`
	PersonID  string `json:"person_id"`
	From      Money  `json:"from"`
	To        Money  `json:"to"`
	// Percent is rounded towards zero, so a notification never claims a
	// larger saving than there is.
	Percent int   `json:"percent"`
	Cents   int64 `json:"cents"`
}

var (
	ErrCurrencyMismatch = errors.New("the prices are in different currencies")
	ErrNotADrop         = errors.New("the price did not fall")
)

// Evaluate decides whether a price change should reach the person.
//
// Returns ErrNotADrop for anything that is not a notifiable fall, which
// the caller treats as an ordinary outcome rather than a failure: most
// price changes are not worth a notification and that is the normal case.
func Evaluate(w Watch, now Money) (Drop, error) {
	if !now.Valid() || !w.PriceAtWatch.Valid() {
		return Drop{}, fmt.Errorf("invalid price")
	}
	if now.Currency != w.PriceAtWatch.Currency {
		// Refused rather than converted. A conversion needs a rate, a rate
		// needs a source and a time, and silently comparing across
		// currencies produces notifications that are simply wrong.
		return Drop{}, ErrCurrencyMismatch
	}

	fell := w.PriceAtWatch.Cents - now.Cents
	if fell <= 0 {
		return Drop{}, ErrNotADrop
	}
	if fell < w.Threshold.MinCents {
		return Drop{}, ErrNotADrop
	}

	// Integer arithmetic throughout. Doing this in floats and rounding at
	// the end is where a 5.000001% drop against a 5% threshold comes from.
	percent := int(fell * 100 / w.PriceAtWatch.Cents)
	if percent < w.Threshold.Percent {
		return Drop{}, ErrNotADrop
	}

	return Drop{
		WatchID:   w.ID,
		ListingID: w.ListingID,
		PersonID:  w.PersonID,
		From:      w.PriceAtWatch,
		To:        now,
		Percent:   percent,
		Cents:     fell,
	}, nil
}

// Lowest returns the cheapest point in a history, and whether there is one.
func Lowest(history []PricePoint) (PricePoint, bool) {
	if len(history) == 0 {
		return PricePoint{}, false
	}
	best := history[0]
	for _, p := range history[1:] {
		if p.Price.Cents < best.Price.Cents {
			best = p
		}
	}
	return best, true
}

// Sorted returns the history oldest first, so a chart does not depend on
// the order rows came back in.
func Sorted(history []PricePoint) []PricePoint {
	out := append([]PricePoint(nil), history...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

// Sparkline reduces a history to at most n points for a small chart.
//
// It keeps the first, the last and the lowest, and fills the rest evenly.
// Taking every nth point instead is simpler and routinely drops the
// lowest price, which is the one point the customer is looking for.
func Sparkline(history []PricePoint, n int) []PricePoint {
	h := Sorted(history)
	if n <= 0 || len(h) == 0 {
		return nil
	}
	if len(h) <= n {
		return h
	}

	lowest := 0
	for i, p := range h {
		if p.Price.Cents < h[lowest].Price.Cents {
			lowest = i
		}
	}

	// Below three points there is no room for the first, the last and the
	// lowest together. The first version kept all three anyway and returned
	// three points for n of 1 or 2, which broke the "at most n" promise.
	// The lowest is the one point the customer is looking for, so it wins:
	// n of 1 is the lowest alone, and n of 2 is the lowest plus the latest
	// price (or the earliest, if the lowest is the latest).
	switch {
	case n == 1:
		return []PricePoint{h[lowest]}
	case n == 2:
		other := len(h) - 1
		if lowest == other {
			other = 0
		}
		if other < lowest {
			return []PricePoint{h[other], h[lowest]}
		}
		return []PricePoint{h[lowest], h[other]}
	}

	keep := map[int]bool{0: true, len(h) - 1: true, lowest: true}

	step := float64(len(h)-1) / float64(n-1)
	for i := 0; i < n && len(keep) < n; i++ {
		keep[int(float64(i)*step)] = true
	}

	idx := make([]int, 0, len(keep))
	for i := range keep {
		idx = append(idx, i)
	}
	sort.Ints(idx)

	out := make([]PricePoint, 0, len(idx))
	for _, i := range idx {
		out = append(out, h[i])
	}
	return out
}
