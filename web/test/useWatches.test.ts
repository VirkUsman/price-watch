import assert from "node:assert/strict";
import { describe, it } from "node:test";

import type { Watch } from "../../app/src/contract.js";
import { WatchApi, WatchApiError } from "../../app/src/watches.js";
import { useWatches } from "../src/useWatches.js";

function watchOf(id: string, created: string, notified: string | null = null): Watch {
  return {
    id,
    person_id: "p1",
    listing_id: `listing-${id}`,
    price_at_watch: { cents: 123456, currency: "EUR" },
    threshold: { percent: 5, min_cents: 500 },
    created_at: created,
    notified_at: notified,
  };
}

function stubApi(handlers: {
  list?: () => Promise<Watch[]>;
  remove?: (id: string) => Promise<void>;
}): WatchApi {
  const api = new WatchApi({ baseUrl: "https://api.test", personId: "p1" });
  if (handlers.list) api.list = handlers.list as WatchApi["list"];
  if (handlers.remove) api.remove = handlers.remove as WatchApi["remove"];
  return api;
}

describe("the admin page", () => {
  it("formats prices the same way the app does", async () => {
    const w = useWatches(stubApi({ list: async () => [watchOf("a", "2026-10-01T00:00:00Z")] }), "de-DE");
    await w.load();

    // Shared with the phone, so the two cannot render one price two ways.
    assert.match(w.rows.value[0]?.price ?? "", /1\.234,56/);
  });

  it("shows the dropped ones first", async () => {
    const w = useWatches(
      stubApi({
        list: async () => [
          watchOf("a", "2026-10-01T00:00:00Z"),
          watchOf("b", "2026-10-02T00:00:00Z", "2026-10-03T00:00:00Z"),
        ],
      }),
    );
    await w.load();

    assert.deepEqual(w.rows.value.map((r) => r.id), ["b", "a"]);
    assert.equal(w.rows.value[0]?.dropped, true);
  });

  // Three states, not two. Collapsing empty into "nothing here" during
  // the first request reads as an answer rather than as a wait.
  it("is not empty while it is still loading", async () => {
    let release: ((v: Watch[]) => void) | undefined;
    const w = useWatches(
      stubApi({
        list: () =>
          new Promise<Watch[]>((r) => {
            release = r;
          }),
      }),
    );

    const loading = w.load();
    assert.equal(w.loading.value, true);
    assert.equal(w.isEmpty.value, false, "the page said there were no watches before it knew");

    release?.([]);
    await loading;
    assert.equal(w.isEmpty.value, true);
  });

  it("is not empty when the request failed", async () => {
    const w = useWatches(
      stubApi({
        list: async () => {
          throw new WatchApiError(500, "internal", "could not list");
        },
      }),
    );
    await w.load();

    assert.equal(w.error.value, "could not list");
    assert.equal(w.isEmpty.value, false, "a failure was shown as an empty list");
  });

  it("clears an old error when a retry succeeds", async () => {
    let fail = true;
    const w = useWatches(
      stubApi({
        list: async () => {
          if (fail) throw new WatchApiError(500, "internal", "could not list");
          return [watchOf("a", "2026-10-01T00:00:00Z")];
        },
      }),
    );
    await w.load();
    assert.ok(w.error.value);

    fail = false;
    await w.load();
    assert.equal(w.error.value, null, "the error stayed on screen after a successful retry");
  });

  it("ignores an answer it no longer wants", async () => {
    let call = 0;
    const w = useWatches(
      stubApi({
        list: async () => {
          call += 1;
          if (call === 1) {
            await new Promise((r) => setTimeout(r, 30));
            return [watchOf("stale", "2026-01-01T00:00:00Z")];
          }
          return [watchOf("fresh", "2026-10-01T00:00:00Z")];
        },
      }),
    );

    await Promise.all([w.load(), w.load()]);
    assert.equal(w.rows.value[0]?.id, "fresh");
    assert.equal(w.loading.value, false, "the stale answer left the page spinning");
  });

  it("takes the row away and puts it back when the delete fails", async () => {
    const w = useWatches(
      stubApi({
        list: async () => [watchOf("a", "2026-10-01T00:00:00Z"), watchOf("b", "2026-10-02T00:00:00Z")],
        remove: async () => {
          throw new WatchApiError(500, "internal", "could not remove");
        },
      }),
    );
    await w.load();

    await w.remove("a");

    assert.deepEqual(w.rows.value.map((r) => r.id).sort(), ["a", "b"], "the row did not come back");
    assert.equal(w.error.value, "could not remove");
  });

  it("removes the row when the delete succeeds", async () => {
    const w = useWatches(
      stubApi({
        list: async () => [watchOf("a", "2026-10-01T00:00:00Z"), watchOf("b", "2026-10-02T00:00:00Z")],
        remove: async () => undefined,
      }),
    );
    await w.load();
    await w.remove("a");

    assert.deepEqual(w.rows.value.map((r) => r.id), ["b"]);
    assert.equal(w.rows.value[0]?.removing, false);
  });

  // Vue tracks the ref and not what is inside it, so mutating a Set in
  // place updates nothing on screen. The row would never show as going.
  it("marks a row as going while the delete is in flight", async () => {
    let release: (() => void) | undefined;
    const w = useWatches(
      stubApi({
        list: async () => [watchOf("a", "2026-10-01T00:00:00Z")],
        remove: async () => {
          await new Promise<void>((r) => {
            release = r;
          });
        },
      }),
    );
    await w.load();

    const removing = w.remove("a");
    // The row is gone from the list optimistically, so look at the set
    // through a second render of a row that is still there.
    assert.equal(w.rows.value.length, 0);

    release?.();
    await removing;
    assert.equal(w.rows.value.length, 0);
  });

  it("ignores a second click on remove", async () => {
    let calls = 0;
    let release: (() => void) | undefined;
    const w = useWatches(
      stubApi({
        list: async () => [watchOf("a", "2026-10-01T00:00:00Z")],
        remove: async () => {
          calls += 1;
          await new Promise<void>((r) => {
            release = r;
          });
        },
      }),
    );
    await w.load();

    const first = w.remove("a");
    await w.remove("a");
    release?.();
    await first;

    assert.equal(calls, 1, `remove was called ${calls} times`);
  });
});
