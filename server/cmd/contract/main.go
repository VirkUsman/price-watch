// Command contract prints the TypeScript contract derived from the Go
// types, so the app and the web page cannot drift from the server.
//
//	go run ./cmd/contract > ../app/src/contract.ts
package main

import (
	"fmt"
	"os"

	"github.com/usmanvirk/price-watch/server/internal/watch"
)

func main() {
	if _, err := fmt.Fprint(os.Stdout, watch.TypeScript()); err != nil {
		fmt.Fprintln(os.Stderr, "contract:", err)
		os.Exit(1)
	}
}
