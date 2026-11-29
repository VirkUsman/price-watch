package watch_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/usmanvirk/price-watch/server/internal/watch"
)

// liveServer is the real handler on a real socket with a real HTTP client,
// as opposed to the recorder the other tests use.
func liveServer(t testing.TB) (*httptest.Server, *watch.MemoryStore) {
	t.Helper()
	store := watch.NewMemoryStore()
	base := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 400; i++ {
		store.RecordPrice("l1", base.Add(time.Duration(i)*time.Hour), eur(int64(50000-i*10)))
	}
	var n atomic.Int64
	h := &watch.Handler{
		Store: store, Log: quiet(), Now: time.Now,
		NewID: func() string { return fmt.Sprintf("w%d", n.Add(1)) },
	}
	srv := httptest.NewServer(h.Routes())
	t.Cleanup(srv.Close)
	return srv, store
}

// The default client keeps two idle connections per host, so a parallel run
// opens and closes sockets until the machine runs out of ephemeral ports.
var client = &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 128}}

func call(t testing.TB, method, url, person, body string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if person != "" {
		req.Header.Set("X-Person-Id", person)
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, b
}

// TestConcurrentWatchersOverRealHTTP: 50 people each create 20 watches at
// once, then each lists, deletes one, and lists again. Run under -race this
// checks the store's locking and that people never see each other's rows.
func TestConcurrentWatchersOverRealHTTP(t *testing.T) {
	srv, _ := liveServer(t)
	var wg sync.WaitGroup
	errs := make(chan error, 50)
	for p := 0; p < 50; p++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			person := fmt.Sprintf("person-%d", p)
			var first string
			for i := 0; i < 20; i++ {
				res, body := call(t, "POST", srv.URL+"/v1/watches", person, `{"listing_id":"l1"}`)
				if res.StatusCode != 201 {
					errs <- fmt.Errorf("%s create: %d %s", person, res.StatusCode, body)
					return
				}
				if i == 0 {
					var w watch.Watch
					_ = json.Unmarshal(body, &w)
					first = w.ID
				}
			}
			_, body := call(t, "GET", srv.URL+"/v1/watches", person, "")
			var list watch.WatchListResponse
			if err := json.Unmarshal(body, &list); err != nil || len(list.Watches) != 20 {
				errs <- fmt.Errorf("%s sees %d watches, %v", person, len(list.Watches), err)
				return
			}
			for _, w := range list.Watches {
				if w.PersonID != person {
					errs <- fmt.Errorf("%s was shown %s's watch", person, w.PersonID)
					return
				}
			}
			if res, _ := call(t, "DELETE", srv.URL+"/v1/watches/"+first, person, ""); res.StatusCode != 204 {
				errs <- fmt.Errorf("%s delete: %d", person, res.StatusCode)
				return
			}
			_, body = call(t, "GET", srv.URL+"/v1/watches", person, "")
			_ = json.Unmarshal(body, &list)
			if len(list.Watches) != 19 {
				errs <- fmt.Errorf("%s has %d after delete, want 19", person, len(list.Watches))
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestUnknownFieldsAndOversizeBodiesAreRefused(t *testing.T) {
	srv, _ := liveServer(t)
	res, _ := call(t, "POST", srv.URL+"/v1/watches", "p", `{"listing_id":"l1","price":1}`)
	if res.StatusCode != 400 {
		t.Fatalf("unknown field accepted with %d", res.StatusCode)
	}
	big := `{"listing_id":"` + strings.Repeat("x", 1<<17) + `"}`
	res, _ = call(t, "POST", srv.URL+"/v1/watches", "p", big)
	if res.StatusCode != 400 {
		t.Fatalf("a 128 KiB body got %d", res.StatusCode)
	}
}

func TestHistoryIsReducedOnTheServer(t *testing.T) {
	srv, _ := liveServer(t)
	res, body := call(t, "GET", srv.URL+"/v1/listings/l1/history", "", "")
	if res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
	var h watch.HistoryResponse
	if err := json.Unmarshal(body, &h); err != nil {
		t.Fatal(err)
	}
	if len(h.Points) > 30 || len(h.Points) < 2 {
		t.Fatalf("%d points", len(h.Points))
	}
	if h.Lowest == nil || h.Lowest.Price.Cents != 50000-399*10 {
		t.Fatalf("lowest is %+v", h.Lowest)
	}
}
