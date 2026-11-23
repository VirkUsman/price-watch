package watch

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"
)

// TypeScript emits the contract as TypeScript interfaces, derived from the
// Go structs by reflection.
//
// Generated rather than written twice. Two hand written copies of the same
// contract stay in step for about a month, and the way they stop is a
// field renamed on the server and still read by the app, which typechecks
// on both sides and is undefined at runtime.
//
// Reflection rather than parsing the source, because reflection sees what
// encoding/json will actually do, including the tag, the omitempty and the
// embedded struct. A parser sees what somebody wrote.
func TypeScript() string {
	types := []any{
		Money{}, Threshold{}, Watch{}, PricePoint{}, Drop{},
		CreateWatchRequest{}, WatchListResponse{}, HistoryResponse{}, ErrorResponse{},
	}

	var b strings.Builder
	b.WriteString("// Generated from the Go types in server/internal/watch.\n")
	b.WriteString("// Do not edit. Run: go run ./server/cmd/contract > app/src/contract.ts\n")
	b.WriteString("//\n")
	b.WriteString("// Two hand written copies of one contract stay in step for about a\n")
	b.WriteString("// month. The way they stop is a field renamed on the server and still\n")
	b.WriteString("// read by the app, which typechecks on both sides and is undefined at\n")
	b.WriteString("// runtime.\n\n")

	for _, t := range types {
		b.WriteString(tsInterface(reflect.TypeOf(t)))
		b.WriteString("\n")
	}
	return b.String()
}

func tsInterface(t reflect.Type) string {
	var b strings.Builder
	fmt.Fprintf(&b, "export interface %s {\n", t.Name())

	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		parts := strings.Split(tag, ",")
		name := parts[0]
		if name == "" {
			name = f.Name
		}
		optional := len(parts) > 1 && contains(parts[1:], "omitempty")

		ts, nullable := tsType(f.Type)
		if nullable {
			ts += " | null"
		}
		q := ""
		if optional {
			q = "?"
		}
		fmt.Fprintf(&b, "  %s%s: %s;\n", name, q, ts)
	}
	b.WriteString("}\n")
	return b.String()
}

func tsType(t reflect.Type) (ts string, nullable bool) {
	// A pointer is the one place Go and TypeScript disagree quietly. A
	// *time.Time encodes as null, and a TypeScript string would let the
	// app read .length on it.
	if t.Kind() == reflect.Pointer {
		inner, _ := tsType(t.Elem())
		return inner, true
	}

	if t == reflect.TypeOf(time.Time{}) {
		// An ISO 8601 string, which is what encoding/json produces. Not
		// Date: JSON.parse does not make one, and typing it as Date is
		// the lie that ends in toISOString is not a function.
		return "string", false
	}

	switch t.Kind() {
	case reflect.String:
		return "string", false
	case reflect.Bool:
		return "boolean", false
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return "number", false
	case reflect.Slice, reflect.Array:
		inner, innerNullable := tsType(t.Elem())
		if innerNullable {
			inner = "(" + inner + " | null)"
		}
		// A nil slice encodes as null, not as []. Typing it as an array
		// alone is how a .map call fails on an empty result, which is the
		// commonest page there is.
		return inner + "[]", true
	case reflect.Map:
		key, _ := tsType(t.Key())
		val, valNullable := tsType(t.Elem())
		if valNullable {
			val += " | null"
		}
		return fmt.Sprintf("Record<%s, %s>", key, val), false
	case reflect.Struct:
		return t.Name(), false
	default:
		return "unknown", false
	}
}

func contains(ss []string, want string) bool {
	for _, s := range ss {
		if s == want {
			return true
		}
	}
	return false
}

// FieldNames lists the JSON names of a type, for the contract test.
func FieldNames(v any) []string {
	t := reflect.TypeOf(v)
	var out []string
	for i := 0; i < t.NumField(); i++ {
		tag := strings.Split(t.Field(i).Tag.Get("json"), ",")[0]
		if tag != "" && tag != "-" {
			out = append(out, tag)
		}
	}
	sort.Strings(out)
	return out
}
