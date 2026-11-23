import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";
import { describe, it } from "node:test";

import type {
  ErrorResponse,
  HistoryResponse,
  Watch,
  WatchListResponse,
} from "../src/contract.js";
import {
  describeWhen,
  formatMoney,
  isNotified,
  saving,
  sortWatches,
  sparklinePoints,
} from "../src/format.js";
import { WatchApi, WatchApiError } from "../src/watches.js";

const here = dirname(fileURLToPath(import.meta.url));

/**
 * The golden files are written by the Go server, so decoding them here is
 * the two halves of the contract meeting.
 *
 * A type generated from the Go structs says what the shape should be.
 * These say what the server actually sent. Both have to agree, and this
 * is the only test in the repository that can tell.
 */
function golden<T>(name: string): T {
  const raw = readFileSync(join(here, "golden", name), "utf8");
  return JSON.parse(raw) as T;
}

describe("the contract the server actually sends", () => {
  it("decodes a watch", () => {
    const w = golden<Watch>("watch.json");

    assert.equal(typeof w.id, "string");
    assert.equal(typeof w.person_id, "string");
    assert.equal(typeof w.listing_id, "string");
    assert.equal(typeof w.price_at_watch.cents, "number");
    assert.equal(w.price_at_watch.currency.length, 3);
    assert.equal(typeof w.threshold.percent, "number");
    assert.equal(typeof w.threshold.min_cents, "number");

    // A Go *time.Time encodes as null, which the generated type says and
    // a hand written one would have got wrong.
    assert.equal(w.notified_at, null);

    // And a Go time.Time is an ISO string, not a Date.
    assert.equal(typeof w.created_at, "string");
    assert.ok(!Number.isNaN(Date.parse(w.created_at)), "created_at does not parse");
  });

  it("decodes a list", () => {
    const list = golden<WatchListResponse>("watch_list.json");
    assert.ok(Array.isArray(list.watches));
    assert.equal(list.watches?.length, 1);
  });

  // The case a new customer sees. A Go nil slice encodes as null, and a
  // .map over it throws, so the handler forces an empty array and this
  // is what says so.
  it("sends an empty list as an array, not null", () => {
    const list = golden<WatchListResponse>("watch_list_empty.json");
    assert.deepEqual(list.watches, [], "an empty list came back as null");
  });

  it("decodes a history", () => {
    const h = golden<HistoryResponse>("history.json");
    assert.equal(typeof h.listing_id, "string");
    assert.ok(Array.isArray(h.points));
    assert.ok(h.lowest !== null);
    assert.equal(typeof h.lowest?.price.cents, "number");

    // Oldest first, because a chart drawn from unsorted points is a
    // scribble.
    const times = (h.points ?? []).map((p) => Date.parse(p.at));
    for (let i = 1; i < times.length; i += 1) {
      assert.ok(times[i]! >= times[i - 1]!, "the points are not in order");
    }
  });

  it("decodes an error, with a code the client can branch on", () => {
    const e = golden<ErrorResponse>("error.json");
    assert.equal(typeof e.error, "string");
    assert.equal(e.code, "missing_listing");
  });
});

describe("formatting, shared by both clients", () => {
  it("formats money in the reader's locale", () => {
    const price = { cents: 123456, currency: "EUR" };
    // Not a hand rolled template: the separator, the symbol and its
    // position differ by locale, and a German customer reading
    // EUR 1,234.56 knows the page was not written for them.
    assert.notEqual(formatMoney(price, "en-GB"), formatMoney(price, "de-DE"));
    assert.match(formatMoney(price, "en-GB"), /1,234\.56/);
    assert.match(formatMoney(price, "de-DE"), /1\.234,56/);
  });

  it("rounds a saving the same way the server does", () => {
    // The server floors, so a notification never claims more than there
    // is. Rounding up here and down there is how a notification says 5%
    // and the screen it opens says 4%.
    const got = saving({ cents: 10000, currency: "EUR" }, { cents: 9410, currency: "EUR" });
    assert.deepEqual(got, { cents: 590, percent: 5 });
  });

  it("reports no saving for a rise or a different currency", () => {
    assert.equal(saving({ cents: 100, currency: "EUR" }, { cents: 200, currency: "EUR" }), null);
    assert.equal(saving({ cents: 100, currency: "EUR" }, { cents: 100, currency: "EUR" }), null);
    assert.equal(saving({ cents: 100, currency: "EUR" }, { cents: 50, currency: "USD" }), null);
  });

  it("scales a sparkline to fractions", () => {
    const points = [100, 200, 300].map((cents, i) => ({
      at: new Date(2026, 0, i + 1).toISOString(),
      price: { cents, currency: "EUR" },
    }));
    assert.deepEqual(sparklinePoints(points), [0, 0.5, 1]);
  });

  // A flat history is the case that breaks a naive version: the range is
  // zero, dividing by it gives NaN, and NaN in SVG renders as nothing
  // while in React Native it throws.
  it("does not divide by zero on a price that has not moved", () => {
    const flat = [1, 2, 3].map((i) => ({
      at: new Date(2026, 0, i).toISOString(),
      price: { cents: 5000, currency: "EUR" },
    }));
    const got = sparklinePoints(flat);
    assert.deepEqual(got, [0.5, 0.5, 0.5]);
    for (const v of got) assert.ok(Number.isFinite(v));
  });

  it("handles an empty history", () => {
    assert.deepEqual(sparklinePoints([]), []);
  });

  it("describes when something happened", () => {
    const now = new Date("2026-10-23T12:00:00Z");
    const ago = (seconds: number): string =>
      describeWhen(new Date(now.getTime() - seconds * 1000).toISOString(), now);

    assert.equal(ago(10), "just now");
    assert.equal(ago(300), "5 minutes ago");
    assert.equal(ago(7200), "2 hours ago");
    assert.equal(ago(3 * 86400), "3 days ago");
    // Past a week it becomes a date, because "97 days ago" is not useful.
    assert.match(ago(40 * 86400), /September|August/);
    assert.equal(describeWhen("not a date", now), "unknown");
  });

  it("puts the watches that have dropped first", () => {
    const base: Omit<Watch, "id" | "notified_at" | "created_at"> = {
      person_id: "p1",
      listing_id: "l1",
      price_at_watch: { cents: 1000, currency: "EUR" },
      threshold: { percent: 5, min_cents: 500 },
    };
    const watches: Watch[] = [
      { ...base, id: "a", created_at: "2026-10-01T00:00:00Z", notified_at: null },
      { ...base, id: "b", created_at: "2026-10-02T00:00:00Z", notified_at: "2026-10-03T00:00:00Z" },
      { ...base, id: "c", created_at: "2026-10-03T00:00:00Z", notified_at: null },
    ];

    const sorted = sortWatches(watches);
    assert.equal(sorted[0]?.id, "b", "the dropped one is not first");
    // Then newest first.
    assert.deepEqual(sorted.slice(1).map((w) => w.id), ["c", "a"]);
    // And the input is not reordered under the caller.
    assert.equal(watches[0]?.id, "a");
  });

  it("knows whether a watch has been notified", () => {
    const w = golden<Watch>("watch.json");
    assert.equal(isNotified(w), false);
    assert.equal(isNotified({ ...w, notified_at: "2026-10-05T00:00:00Z" }), true);
  });
});

describe("the api client", () => {
  function fakeFetch(res: Response): { fetch: typeof globalThis.fetch; calls: RequestInit[] } {
    const calls: RequestInit[] = [];
    const fetch = (async (_url: string | URL | Request, init?: RequestInit) => {
      calls.push(init ?? {});
      return res.clone();
    }) as typeof globalThis.fetch;
    return { fetch, calls };
  }

  function json(body: unknown, status = 200): Response {
    return new Response(JSON.stringify(body), {
      status,
      headers: { "content-type": "application/json" },
    });
  }

  it("sends the person on every request", async () => {
    const { fetch, calls } = fakeFetch(json(golden<WatchListResponse>("watch_list.json")));
    const api = new WatchApi({ baseUrl: "https://api.test", personId: "p1", fetch });

    await api.list();
    const headers = calls[0]?.headers as Record<string, string>;
    assert.equal(headers["x-person-id"], "p1");
  });

  it("turns a null list into an empty array", async () => {
    // A server written in a hurry sends a Go nil slice, which is null.
    // Defending here costs one line and saves a crash on the emptiest
    // screen there is.
    const { fetch } = fakeFetch(json({ watches: null }));
    const api = new WatchApi({ baseUrl: "https://api.test", personId: "p1", fetch });

    assert.deepEqual(await api.list(), []);
  });

  it("raises the server's own error code", async () => {
    const { fetch } = fakeFetch(json(golden<ErrorResponse>("error.json"), 400));
    const api = new WatchApi({ baseUrl: "https://api.test", personId: "p1", fetch });

    await assert.rejects(
      () => api.create(""),
      (e: unknown) => e instanceof WatchApiError && e.code === "missing_listing" && e.status === 400,
    );
  });

  it("handles a 204 with no body", async () => {
    const { fetch } = fakeFetch(new Response(null, { status: 204 }));
    const api = new WatchApi({ baseUrl: "https://api.test", personId: "p1", fetch });
    await api.remove("w1");
  });

  it("sends a null threshold rather than leaving the field out", async () => {
    const { fetch, calls } = fakeFetch(json(golden<Watch>("watch.json"), 201));
    const api = new WatchApi({ baseUrl: "https://api.test", personId: "p1", fetch });

    await api.create("l1");
    // The server uses DisallowUnknownFields and takes a *Threshold, so
    // null is the shape it expects for "use the default".
    assert.deepEqual(JSON.parse(calls[0]?.body as string), {
      listing_id: "l1",
      threshold: null,
    });
  });
});
