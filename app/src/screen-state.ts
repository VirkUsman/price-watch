import type { Watch } from "./contract.js";
import { sortWatches } from "./format.js";
import { WatchApiError, type WatchApi } from "./watches.js";

/**
 * The state behind the watch list screen, with no framework in it.
 *
 * Everything a screen does that is worth testing lives here: what it
 * shows while loading, what it shows when the list is empty against when
 * a request failed, and what it does when somebody taps remove twice.
 *
 * Keeping it out of the component means it is tested by running it rather
 * than by rendering it, and the same object drives the React Native
 * screen and the Vue page.
 */

export type ScreenState =
  | { status: "loading" }
  /** Loaded and empty is not the same as failed, and the two screens differ. */
  | { status: "empty" }
  | { status: "ready"; watches: Watch[]; removing: ReadonlySet<string> }
  | { status: "failed"; message: string; retryable: boolean };

export type Listener = (s: ScreenState) => void;

export class WatchListModel {
  private state: ScreenState = { status: "loading" };
  private listeners = new Set<Listener>();
  private watches: Watch[] = [];
  private removing = new Set<string>();
  /** Guards against an answer from a request the screen no longer wants. */
  private generation = 0;

  constructor(private readonly api: WatchApi) {}

  current(): ScreenState {
    return this.state;
  }

  subscribe(fn: Listener): () => void {
    this.listeners.add(fn);
    fn(this.state);
    return () => this.listeners.delete(fn);
  }

  private set(s: ScreenState): void {
    this.state = s;
    for (const fn of this.listeners) fn(s);
  }

  private publish(): void {
    if (this.watches.length === 0) {
      this.set({ status: "empty" });
      return;
    }
    this.set({
      status: "ready",
      watches: sortWatches(this.watches),
      removing: new Set(this.removing),
    });
  }

  /**
   * Loads the list.
   *
   * The generation counter is why a stale answer cannot overwrite a fresh
   * one. Pull to refresh twice quickly and the first request can land
   * second, which without this puts the older list on screen and leaves
   * it there until something else happens.
   */
  async load(): Promise<void> {
    const mine = ++this.generation;
    this.set({ status: "loading" });

    try {
      const watches = await this.api.list();
      if (mine !== this.generation) return;
      this.watches = watches;
      this.removing.clear();
      this.publish();
    } catch (e) {
      if (mine !== this.generation) return;
      this.set({
        status: "failed",
        message: e instanceof WatchApiError ? e.message : "could not load your watches",
        // A 4xx will say the same thing again, so offering a retry button
        // is offering something that cannot work.
        retryable: !(e instanceof WatchApiError) || e.status >= 500,
      });
    }
  }

  /**
   * Removes a watch, taking it off the screen before the server answers.
   *
   * The row is put back if the request fails, which is the half of an
   * optimistic update that usually gets left out, and the half that
   * matters: without it a failed delete looks like a successful one until
   * the next refresh.
   */
  async remove(watchId: string): Promise<void> {
    if (this.removing.has(watchId)) return; // a second tap

    const before = this.watches;
    this.removing.add(watchId);
    this.watches = this.watches.filter((w) => w.id !== watchId);
    this.publish();

    try {
      await this.api.remove(watchId);
      this.removing.delete(watchId);
      this.publish();
    } catch (e) {
      this.watches = before;
      this.removing.delete(watchId);
      this.publish();
      throw e;
    }
  }

  /** Adds a watch and puts it in the list without reloading everything. */
  async add(listingId: string): Promise<Watch> {
    const created = await this.api.create(listingId);
    this.watches = [...this.watches, created];
    this.publish();
    return created;
  }
}
