package watch_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// The golden responses are written by the Go server and read by the
// TypeScript tests.
//
// This is the part that makes "one contract, three clients" more than a
// claim. The generated types say what the shapes are; these say what the
// server actually sends, and the TypeScript suite decodes them. A field
// that changes name breaks the Go test that regenerates these and the
// Node test that reads them, which is two chances to notice before an app
// does.
//
//	UPDATE_GOLDEN=1 go test ./internal/watch/
func TestWriteGoldenResponses(t *testing.T) {
	mux, _ := server(t)

	created := do(t, mux, "POST", "/v1/watches", "p1", `{"listing_id":"l1"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("creating: %d %s", created.Code, created.Body)
	}

	cases := map[string]string{
		"watch.json":            created.Body.String(),
		"watch_list.json":       do(t, mux, "GET", "/v1/watches", "p1", "").Body.String(),
		"watch_list_empty.json": do(t, mux, "GET", "/v1/watches", "nobody", "").Body.String(),
		"history.json":          do(t, mux, "GET", "/v1/listings/l1/history", "p1", "").Body.String(),
		"error.json":            do(t, mux, "POST", "/v1/watches", "p1", `{}`).Body.String(),
	}

	dir := filepath.Join("..", "..", "..", "app", "test", "golden")
	update := os.Getenv("UPDATE_GOLDEN") == "1"
	if update {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	for name, body := range cases {
		var pretty any
		if err := json.Unmarshal([]byte(body), &pretty); err != nil {
			t.Fatalf("%s is not json: %v\n%s", name, err, body)
		}
		formatted, err := json.MarshalIndent(pretty, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		formatted = append(formatted, '\n')

		path := filepath.Join(dir, name)
		if update {
			if err := os.WriteFile(path, formatted, 0o600); err != nil {
				t.Fatal(err)
			}
			continue
		}

		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%v. Run: UPDATE_GOLDEN=1 go test ./internal/watch/", err)
		}
		if string(want) != string(formatted) {
			t.Errorf("%s has changed shape.\n--- committed ---\n%s\n--- now ---\n%s",
				name, want, formatted)
		}
	}
}
