package watch

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"sync"
	"time"
)

// The request and response shapes. They are in the contract too, so the
// app's types come from here rather than from somebody reading the
// handler.

type CreateWatchRequest struct {
	ListingID string     `json:"listing_id"`
	Threshold *Threshold `json:"threshold"`
}

type WatchListResponse struct {
	Watches []Watch `json:"watches"`
}

type HistoryResponse struct {
	ListingID string       `json:"listing_id"`
	Points    []PricePoint `json:"points"`
	Lowest    *PricePoint  `json:"lowest"`
}

type ErrorResponse struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

// Store holds watches and prices.
type Store interface {
	Create(w Watch) error
	Delete(personID, watchID string) error
	ListFor(personID string) ([]Watch, error)
	History(listingID string) ([]PricePoint, error)
	CurrentPrice(listingID string) (Money, bool)
}

type Handler struct {
	Store Store
	Log   *slog.Logger
	Now   func() time.Time
	NewID func() string
}

func (h *Handler) Routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/watches", h.list)
	mux.HandleFunc("POST /v1/watches", h.create)
	mux.HandleFunc("DELETE /v1/watches/{id}", h.remove)
	mux.HandleFunc("GET /v1/listings/{id}/history", h.history)
	return mux
}

func (h *Handler) person(r *http.Request) string {
	return r.Header.Get("X-Person-Id")
}

func write(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg, reason string) {
	write(w, code, ErrorResponse{Error: msg, Code: reason})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	person := h.person(r)
	if person == "" {
		fail(w, http.StatusUnauthorized, "no person", "unauthenticated")
		return
	}
	watches, err := h.Store.ListFor(person)
	if err != nil {
		h.Log.Error("listing watches", "err", err)
		fail(w, http.StatusInternalServerError, "could not list watches", "internal")
		return
	}
	// Never nil. A nil slice encodes as null, and the app's .map on it
	// fails on the empty case, which is what a new customer sees.
	if watches == nil {
		watches = []Watch{}
	}
	write(w, http.StatusOK, WatchListResponse{Watches: watches})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	person := h.person(r)
	if person == "" {
		fail(w, http.StatusUnauthorized, "no person", "unauthenticated")
		return
	}

	var req CreateWatchRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, "malformed body", "malformed")
		return
	}
	if req.ListingID == "" {
		fail(w, http.StatusBadRequest, "listing_id is required", "missing_listing")
		return
	}

	threshold := DefaultThreshold()
	if req.Threshold != nil {
		if err := req.Threshold.Valid(); err != nil {
			fail(w, http.StatusBadRequest, err.Error(), "bad_threshold")
			return
		}
		threshold = *req.Threshold
	}

	price, ok := h.Store.CurrentPrice(req.ListingID)
	if !ok {
		fail(w, http.StatusNotFound, "no such listing", "not_found")
		return
	}

	watch := Watch{
		ID:           h.NewID(),
		PersonID:     person,
		ListingID:    req.ListingID,
		PriceAtWatch: price,
		Threshold:    threshold,
		CreatedAt:    h.Now(),
	}
	if err := h.Store.Create(watch); err != nil {
		h.Log.Error("creating a watch", "err", err)
		fail(w, http.StatusInternalServerError, "could not create the watch", "internal")
		return
	}
	write(w, http.StatusCreated, watch)
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	person := h.person(r)
	if person == "" {
		fail(w, http.StatusUnauthorized, "no person", "unauthenticated")
		return
	}
	err := h.Store.Delete(person, r.PathValue("id"))
	if errors.Is(err, ErrNotFound) {
		// Deleting something that is not there succeeds. An app that
		// retried a delete should not be told it failed.
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		h.Log.Error("deleting a watch", "err", err)
		fail(w, http.StatusInternalServerError, "could not delete the watch", "internal")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) history(w http.ResponseWriter, r *http.Request) {
	listingID := r.PathValue("id")
	points, err := h.Store.History(listingID)
	if err != nil {
		h.Log.Error("reading history", "err", err)
		fail(w, http.StatusInternalServerError, "could not read the history", "internal")
		return
	}
	if len(points) == 0 {
		fail(w, http.StatusNotFound, "no price history", "not_found")
		return
	}

	// Reduced here rather than in the client. Three clients would
	// otherwise each implement it, and two of them would drop the lowest
	// point, which is the one the customer is looking for.
	reduced := Sparkline(points, 30)
	low, _ := Lowest(points)

	write(w, http.StatusOK, HistoryResponse{
		ListingID: listingID,
		Points:    reduced,
		Lowest:    &low,
	})
}

// ErrNotFound is returned by a Store for a watch that is not there.
var ErrNotFound = errors.New("not found")

// MemoryStore is an in process Store.
type MemoryStore struct {
	mu      sync.RWMutex
	watches map[string]Watch
	prices  map[string][]PricePoint
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{watches: map[string]Watch{}, prices: map[string][]PricePoint{}}
}

func (s *MemoryStore) Create(w Watch) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.watches[w.ID] = w
	return nil
}

func (s *MemoryStore) Delete(personID, watchID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.watches[watchID]
	// Checked against the person, or anybody can delete anybody's watch
	// by guessing an id.
	if !ok || w.PersonID != personID {
		return ErrNotFound
	}
	delete(s.watches, watchID)
	return nil
}

func (s *MemoryStore) ListFor(personID string) ([]Watch, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []Watch
	for _, w := range s.watches {
		if w.PersonID == personID {
			out = append(out, w)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (s *MemoryStore) History(listingID string) ([]PricePoint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]PricePoint(nil), s.prices[listingID]...), nil
}

func (s *MemoryStore) CurrentPrice(listingID string) (Money, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	h := s.prices[listingID]
	if len(h) == 0 {
		return Money{}, false
	}
	sorted := Sorted(h)
	return sorted[len(sorted)-1].Price, true
}

// RecordPrice adds an observation, for the tests and the seed data.
func (s *MemoryStore) RecordPrice(listingID string, at time.Time, price Money) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prices[listingID] = append(s.prices[listingID], PricePoint{At: at, Price: price})
}
