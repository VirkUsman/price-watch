import assert from "node:assert/strict";
import { spawn, spawnSync, type ChildProcess } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { after, before, describe, it } from "node:test";

import { WatchApi, WatchApiError } from "../src/watches.js";

// The TypeScript client against the real Go server, as a process on a real
// socket. The golden files prove the JSON shape; this proves the two
// programs actually talk: headers, status codes, 204s, errors and all.
//
// Needs the Go toolchain. Without it the suite is skipped, not failed, so
// `npm test` still works on a machine that only has Node.

const serverDir = resolve(process.cwd(), "..", "server");
const haveGo = spawnSync("go", ["version"]).status === 0;

describe("against the Go server", { skip: haveGo ? false : "go is not installed" }, () => {
  let child: ChildProcess;
  let tmp: string;
  let base = "";

  before(async () => {
    tmp = mkdtempSync(join(tmpdir(), "pricewatch-"));
    const bin = join(tmp, "pricewatchd");
    const build = spawnSync("go", ["build", "-o", bin, "./cmd/pricewatchd"], { cwd: serverDir });
    assert.equal(build.status, 0, String(build.stderr));

    child = spawn(bin, ["-addr", "127.0.0.1:0"], { stdio: ["ignore", "pipe", "inherit"] });
    base = await new Promise<string>((resolveUrl, reject) => {
      const timer = setTimeout(() => reject(new Error("the server did not announce an address")), 10_000);
      child.stdout?.on("data", (d: Buffer) => {
        const m = /listening on (http:\/\/\S+)/.exec(String(d));
        if (m?.[1]) {
          clearTimeout(timer);
          resolveUrl(m[1]);
        }
      });
      child.on("exit", (code) => reject(new Error(`the server exited with ${code}`)));
    });
  });

  after(() => {
    child?.kill("SIGTERM");
    if (tmp) rmSync(tmp, { recursive: true, force: true });
  });

  it("an empty list is an empty array, not null", async () => {
    const api = new WatchApi({ baseUrl: base, personId: "nobody" });
    assert.deepEqual(await api.list(), []);
  });

  it("creates, lists and removes a watch", async () => {
    const api = new WatchApi({ baseUrl: base, personId: "alice" });
    const w = await api.create("l1");
    assert.equal(w.person_id, "alice");
    assert.equal(w.price_at_watch.cents, 48000);
    assert.equal(w.notified_at, null);
    assert.deepEqual(w.threshold, { percent: 5, min_cents: 500 });

    const list = await api.list();
    assert.equal(list.length, 1);
    assert.equal(list[0]?.id, w.id);

    await api.remove(w.id);
    assert.deepEqual(await api.list(), []);
    await api.remove(w.id); // already gone: still fine
  });

  it("keeps people apart", async () => {
    const a = new WatchApi({ baseUrl: base, personId: "a" });
    const b = new WatchApi({ baseUrl: base, personId: "b" });
    const w = await a.create("l1");
    assert.deepEqual(await b.list(), []);
    await b.remove(w.id); // not b's, so a no-op
    assert.equal((await a.list()).length, 1);
  });

  it("surfaces the server's error codes", async () => {
    const api = new WatchApi({ baseUrl: base, personId: "carol" });
    await assert.rejects(api.create("nope"), (e: unknown) => e instanceof WatchApiError && e.status === 404 && e.code === "not_found");
    await assert.rejects(
      api.create("l1", { percent: 0, min_cents: 0 }),
      (e: unknown) => e instanceof WatchApiError && e.status === 400 && e.code === "bad_threshold",
    );
    const anon = new WatchApi({ baseUrl: base, personId: "" });
    await assert.rejects(anon.list(), (e: unknown) => e instanceof WatchApiError && e.status === 401);
  });

  it("reads a reduced history that still contains the lowest price", async () => {
    const api = new WatchApi({ baseUrl: base, personId: "dave" });
    const h = await api.history("l2");
    const points = h.points ?? [];
    assert.ok(points.length > 1 && points.length <= 30);
    const min = Math.min(...points.map((p) => p.price.cents));
    assert.equal(h.lowest?.price.cents, min);
  });
});
