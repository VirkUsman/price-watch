import assert from "node:assert/strict";
import { describe, it } from "node:test";

import type { Watch } from "../src/contract.js";
import { WatchListModel, type ScreenState } from "../src/screen-state.js";
import { WatchApi, WatchApiError } from "../src/watches.js";

function watchOf(id: string, created: string, notified: string | null = null): Watch {
  return {
    id,
    person_id: "p1",
    listing_id: `listing-${id}`,
    price_at_watch: { cents: 48000, currency: "EUR" },
    threshold: { percent: 5, min_cents: 500 },
    created_at: created,
    notified_at: notified,
  };
}

/** A WatchApi whose answers the test controls. */
function stubApi(handlers: {
  list?: () => Promise<Watch[]>;
  remove?: (id: string) => Promise<void>;
  create?: (listingId: string) => Promise<Watch>;
}): WatchApi {
  const api = new WatchApi({ baseUrl: "https://api.test", personId: "p1" });
  if (handlers.list) api.list = handlers.list as WatchApi["list"];
  if (handlers.remove) api.remove = handlers.remove as WatchApi["remove"];
  if (handlers.create) api.create = handlers.create as WatchApi["create"];
  return api;
}

function record(model: WatchListModel): ScreenState[] {
  const seen: ScreenState[] = [];
  model.subscribe((s) => seen.push(s));
  return seen;
}

describe("the watch list screen", () => {
  it("loads and shows the list", async () => {
    const model = new WatchListModel(
      stubApi({ list: async () => [watchOf("a", "2026-10-01T00:00:00Z")] }),
    );
    const seen = record(model);

    await model.load();

    assert.deepEqual(seen.map((s) => s.status), ["loading", "loading", "ready"]);
    const last = seen.at(-1);
    assert.equal(last?.status === "ready" && last.watches.length, 1);
  });

  // Loaded and empty is not the same as failed. One offers a way to
  // start and the other a way to retry, and showing the retry on an
  // empty list tells somebody their watches failed to load when they
  // simply have none.
  it("tells an empty list apart from a failure", async () => {
    const empty = new WatchListModel(stubApi({ list: async () => [] }));
    await empty.load();
    assert.equal(empty.current().status, "empty");

    const broken = new WatchListModel(
      stubApi({
        list: async () => {
          throw new WatchApiError(500, "internal", "could not list watches");
        },
      }),
    );
    await broken.load();
    assert.equal(broken.current().status, "failed");
  });

  it("offers a retry for a server error and not for a client one", async () => {
    for (const [status, retryable] of [
      [500, true],
      [503, true],
      [400, false],
      [404, false],
    ] as const) {
      const model = new WatchListModel(
        stubApi({
          list: async () => {
            throw new WatchApiError(status, "x", "nope");
          },
        }),
      );
      await model.load();
      const s = model.current();
      assert.equal(
        s.status === "failed" && s.retryable,
        retryable,
        `a ${status} offered retryable=${s.status === "failed" && s.retryable}`,
      );
    }
  });

  it("puts the watches that have dropped first", async () => {
    const model = new WatchListModel(
      stubApi({
        list: async () => [
          watchOf("a", "2026-10-01T00:00:00Z"),
          watchOf("b", "2026-10-02T00:00:00Z", "2026-10-03T00:00:00Z"),
          watchOf("c", "2026-10-03T00:00:00Z"),
        ],
      }),
    );
    await model.load();

    const s = model.current();
    assert.equal(s.status, "ready");
    if (s.status !== "ready") return;
    assert.deepEqual(s.watches.map((w) => w.id), ["b", "c", "a"]);
  });

  /**
   * Pull to refresh twice quickly and the first request can land second.
   * Without the generation counter the older list goes on screen and
   * stays there until something else happens, which looks like the
   * refresh did nothing.
   */
  it("ignores an answer from a request it no longer wants", async () => {
    let call = 0;
    const model = new WatchListModel(
      stubApi({
        list: async () => {
          call += 1;
          if (call === 1) {
            // The first request is slow and returns stale data.
            await new Promise((r) => setTimeout(r, 30));
            return [watchOf("stale", "2026-01-01T00:00:00Z")];
          }
          return [watchOf("fresh", "2026-10-01T00:00:00Z")];
        },
      }),
    );

    const first = model.load();
    const second = model.load();
    await Promise.all([first, second]);

    const s = model.current();
    assert.equal(s.status, "ready");
    if (s.status !== "ready") return;
    assert.equal(s.watches[0]?.id, "fresh", "a stale answer overwrote a fresh one");
  });

  it("takes a row off the screen before the server answers", async () => {
    let release: (() => void) | undefined;
    const model = new WatchListModel(
      stubApi({
        list: async () => [watchOf("a", "2026-10-01T00:00:00Z"), watchOf("b", "2026-10-02T00:00:00Z")],
        remove: async () => {
          await new Promise<void>((r) => {
            release = r;
          });
        },
      }),
    );
    await model.load();

    const removing = model.remove("a");

    const s = model.current();
    assert.equal(s.status, "ready");
    if (s.status !== "ready") return;
    assert.deepEqual(s.watches.map((w) => w.id), ["b"], "the row was still there");
    assert.ok(s.removing.has("a"), "the row is not marked as going");

    release?.();
    await removing;
    assert.equal(model.current().status, "ready");
  });

  /**
   * The half of an optimistic update that usually gets left out, and the
   * half that matters: without it a failed delete looks exactly like a
   * successful one until the next refresh.
   */
  it("puts the row back when the delete fails", async () => {
    const model = new WatchListModel(
      stubApi({
        list: async () => [watchOf("a", "2026-10-01T00:00:00Z"), watchOf("b", "2026-10-02T00:00:00Z")],
        remove: async () => {
          throw new WatchApiError(500, "internal", "could not delete");
        },
      }),
    );
    await model.load();

    await assert.rejects(() => model.remove("a"));

    const s = model.current();
    assert.equal(s.status, "ready");
    if (s.status !== "ready") return;
    assert.deepEqual(s.watches.map((w) => w.id).sort(), ["a", "b"], "the row did not come back");
    assert.equal(s.removing.size, 0);
  });

  it("ignores a second tap on remove", async () => {
    let calls = 0;
    let release: (() => void) | undefined;
    const model = new WatchListModel(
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
    await model.load();

    const first = model.remove("a");
    await model.remove("a"); // the second tap
    release?.();
    await first;

    assert.equal(calls, 1, `remove was called ${calls} times`);
  });

  it("adds without reloading the whole list", async () => {
    let lists = 0;
    const model = new WatchListModel(
      stubApi({
        list: async () => {
          lists += 1;
          return [watchOf("a", "2026-10-01T00:00:00Z")];
        },
        create: async () => watchOf("new", "2026-10-05T00:00:00Z"),
      }),
    );
    await model.load();
    assert.equal(lists, 1);

    await model.add("listing-new");

    const s = model.current();
    assert.equal(s.status, "ready");
    if (s.status !== "ready") return;
    assert.equal(s.watches.length, 2);
    assert.equal(lists, 1, "adding one watch refetched the whole list");
  });

  it("goes from empty to ready when the first watch is added", async () => {
    const model = new WatchListModel(
      stubApi({
        list: async () => [],
        create: async () => watchOf("first", "2026-10-05T00:00:00Z"),
      }),
    );
    await model.load();
    assert.equal(model.current().status, "empty");

    await model.add("listing-1");
    assert.equal(model.current().status, "ready");
  });

  it("stops telling a listener that has unsubscribed", async () => {
    const model = new WatchListModel(stubApi({ list: async () => [] }));
    let calls = 0;
    const unsubscribe = model.subscribe(() => {
      calls += 1;
    });
    const afterSubscribe = calls;

    unsubscribe();
    await model.load();

    assert.equal(calls, afterSubscribe, "a screen that went away was still being updated");
  });
});
