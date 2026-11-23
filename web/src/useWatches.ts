import { computed, ref, shallowRef, type Ref } from "vue";

import type { Watch } from "../../app/src/contract.js";
import { formatMoney, sortWatches } from "../../app/src/format.js";
import { WatchApiError, type WatchApi } from "../../app/src/watches.js";

/**
 * The composable the admin page uses.
 *
 * It imports the contract and the formatting from the app package rather
 * than keeping its own copies. A native app and a web page rendering the
 * same price two ways is a difference nobody notices until a customer
 * sends a screenshot of each.
 */

export interface WatchRow {
  id: string;
  listingId: string;
  price: string;
  dropped: boolean;
  removing: boolean;
}

export interface UseWatches {
  rows: Ref<WatchRow[]>;
  loading: Ref<boolean>;
  error: Ref<string | null>;
  isEmpty: Ref<boolean>;
  load: () => Promise<void>;
  remove: (id: string) => Promise<void>;
}

export function useWatches(api: WatchApi, locale = "en-GB"): UseWatches {
  const watches = shallowRef<Watch[]>([]);
  const removing = ref(new Set<string>());
  const loading = ref(false);
  const error = ref<string | null>(null);
  let generation = 0;

  const rows = computed<WatchRow[]>(() =>
    sortWatches(watches.value).map((w) => ({
      id: w.id,
      listingId: w.listing_id,
      price: formatMoney(w.price_at_watch, locale),
      dropped: w.notified_at !== null,
      removing: removing.value.has(w.id),
    })),
  );

  // Empty is only empty once something has loaded and nothing went
  // wrong. Without the other two the page shows "no watches yet" for the
  // whole of the first request, which reads as an answer rather than as
  // a wait.
  const isEmpty = computed(
    () => !loading.value && error.value === null && watches.value.length === 0,
  );

  async function load(): Promise<void> {
    const mine = ++generation;
    loading.value = true;
    error.value = null;

    try {
      const got = await api.list();
      if (mine !== generation) return;
      watches.value = got;
    } catch (e) {
      if (mine !== generation) return;
      error.value = e instanceof WatchApiError ? e.message : "could not load the watches";
    } finally {
      if (mine === generation) loading.value = false;
    }
  }

  async function remove(id: string): Promise<void> {
    if (removing.value.has(id)) return;

    const before = watches.value;
    // A new Set each time rather than mutating, because Vue tracks the
    // ref and not what is inside it, and mutating in place updates
    // nothing on screen.
    removing.value = new Set(removing.value).add(id);
    watches.value = watches.value.filter((w) => w.id !== id);

    try {
      await api.remove(id);
    } catch (e) {
      watches.value = before;
      error.value = e instanceof WatchApiError ? e.message : "could not remove the watch";
    } finally {
      const next = new Set(removing.value);
      next.delete(id);
      removing.value = next;
    }
  }

  return { rows, loading, error, isEmpty, load, remove };
}
