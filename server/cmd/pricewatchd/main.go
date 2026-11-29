// Command pricewatchd serves the price watch API from an in memory store
// seeded with a few listings, so the clients can be run against the real
// handlers.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/usmanvirk/price-watch/server/internal/watch"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address, port 0 picks a free one")
	flag.Parse()

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	store := watch.NewMemoryStore()
	seed(store)

	var next atomic.Int64
	h := &watch.Handler{
		Store: store,
		Log:   log,
		Now:   time.Now,
		NewID: func() string { return fmt.Sprintf("w%d", next.Add(1)) },
	}

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Error("listen", "err", err)
		os.Exit(1)
	}
	// Printed on its own line so a test that started this on port 0 can
	// read where it ended up.
	fmt.Printf("listening on http://%s\n", ln.Addr())

	srv := &http.Server{Handler: h.Routes(), ReadHeaderTimeout: 5 * time.Second}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()

	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Error("serve", "err", err)
		os.Exit(1)
	}
}

func seed(s *watch.MemoryStore) {
	base := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	eur := func(c int64) watch.Money { return watch.Money{Cents: c, Currency: "EUR"} }
	for i, c := range []int64{52000, 51000, 49000, 48000} {
		s.RecordPrice("l1", base.AddDate(0, 0, i), eur(c))
	}
	// A long history, to exercise the server side reduction.
	for i := 0; i < 400; i++ {
		s.RecordPrice("l2", base.Add(time.Duration(i)*time.Hour), eur(int64(30000+(i*37)%2500)))
	}
	s.RecordPrice("l3", base, watch.Money{Cents: 1999, Currency: "USD"})
}
