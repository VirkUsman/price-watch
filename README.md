# price-watch

_Built with AI assistance._

One feature across three codebases: a Go service, a React Native screen
and a Vue admin page, with the contract generated from the Go types so the
three cannot drift.

Watch a listing, and be told when the price falls far enough to matter.

```
server/internal/watch/     the feature, and the contract generator
server/cmd/contract/       go run ./cmd/contract > app/src/contract.ts
app/src/contract.ts        generated. Do not edit
app/src/format.ts          formatting both front ends share
app/src/screen-state.ts    what the screen does, with no framework in it
app/src/WatchListScreen.tsx
web/src/useWatches.ts      the same, as a Vue composable
web/src/WatchTable.vue
```

74 tests: 34 in Go, 30 in the app package, 10 in the web one.

## The contract is generated, and the generator is tested

Two hand written copies of one contract stay in step for about a month.
The way they stop is a field renamed on the server and still read by the
app: both sides typecheck, and the value is `undefined` at runtime.

So the TypeScript comes from the Go structs, by reflection:

    go run ./server/cmd/contract > app/src/contract.ts

Reflection rather than parsing the source, because reflection sees what
`encoding/json` will actually do, including the tag, the `omitempty` and
the embedded struct. A parser sees what somebody wrote.

Two things it gets right that a hand written copy usually does not:

    notified_at: string | null;   // a Go *time.Time encodes as null
    watches: Watch[] | null;      // and so does a nil slice

A `time.Time` becomes `string`, not `Date`, because `JSON.parse` does not
make a `Date` and typing it as one ends in `toISOString is not a function`.

**A Go test fails if the committed file is stale**, because a generated
file that is out of date is worse than none: it typechecks.

### Renaming one field breaks both sides

That was checked rather than assumed. Renaming `price_at_watch` to
`watch_price` on the Go struct:

    Go:          5 tests fail
    TypeScript:  error TS2339: Property 'price_at_watch' does not exist on type 'Watch'

## Golden responses cross the language boundary

The generated types say what the shape *should* be. The golden files say
what the server *actually sends*, and the TypeScript suite decodes them.

    UPDATE_GOLDEN=1 go test ./internal/watch/   # Go writes them
    npm test                                    # TypeScript reads them

It is the only test here that can see both halves at once. The one it
earns its place for is `watch_list_empty.json`: a Go nil slice encodes as
`null`, a `.map` over it throws, and the screen it throws on is the one a
new customer sees first. The handler forces `[]`, and that file is what
says so.

## The feature itself

**A drop has to clear a percentage and an absolute floor.** A percentage
alone sends a notification about 40 cents off a phone case. An absolute
alone sends nothing about 30 euros off a laptop. The pair is the only
version that behaves on a catalogue spanning both.

**Measured against the price when watching began**, not the last price.
Against the last one, a slow slide never triggers anything.

**Integer arithmetic throughout**, and the percentage rounds towards zero,
so a notification never claims a larger saving than there is. There is a
test over several thousand pairs that says so.

**Currencies are never compared.** Converting needs a rate, a rate needs a
source and a time, and comparing without one produces notifications that
are simply wrong.

**The sparkline is reduced on the server**, keeping the first point, the
last and the lowest. Taking every nth point is simpler and routinely drops
the lowest price, which is the one the customer is looking for. Doing it
in the clients means three implementations and two of them wrong.

## The screen logic is not in the components

Everything the screen decides lives in `WatchListModel`, a plain object,
and in `useWatches`, a composable. Both are tested by running them.

The three things worth having tests for:

**Loading, empty and failed are three states.** Collapsing empty into
"nothing here" during the first request reads as an answer rather than as
a wait, and showing a retry button on an empty list tells somebody their
watches failed to load when they simply have none.

**A stale answer cannot overwrite a fresh one.** Pull to refresh twice
quickly and the first request can land second. A generation counter drops
the answer nobody is waiting for any more.

**A failed delete puts the row back.** This is the half of an optimistic
update that gets left out, and the half that matters: without it a failed
delete looks exactly like a successful one until the next refresh.

In the Vue version, `removing` is replaced rather than mutated, because
Vue tracks the ref and not what is inside it, so mutating a `Set` in place
updates nothing on screen.

## Build and test

    cd server && go test ./...
    cd app    && npm test
    cd web    && npm test && npx vue-tsc --noEmit

    # after changing any Go type
    cd server && go run ./cmd/contract > ../app/src/contract.ts
    UPDATE_GOLDEN=1 go test ./internal/watch/

## React Native is not installed, and the screen still compiles

`app/types/react-native.d.ts` declares the handful of components the
screen uses.

Installing React Native so CI can typecheck one file pulls in a toolchain
measured in hundreds of megabytes, for no coverage the tests do not
already give, since everything the screen decides is in `WatchListModel`.
What the shim buys is that the screen is really compiled rather than left
out of the build and quietly rotting. It is a shim, it says so, and a real
app would delete it and import the real thing.

The Vue single file component has no such compromise: `vue-tsc`
typechecks it, template included.

## Not done here

**Nothing is rendered in a test.** No React Test Renderer, no Vue Test
Utils. The components are thin on purpose and their logic is tested
elsewhere, but that means a mistake in the markup, in the accessibility
labels or in a `v-if` is not caught here.

**No notification delivery.** `Evaluate` decides that a drop is worth
telling somebody about and something else has to send it.

**No persistence.** The store is in memory. The Postgres version is
another repository's problem and does not change anything above it.

**No price collection.** Prices arrive through `RecordPrice`, and where
they come from is out of scope.
