import type { Money, PricePoint, Watch } from "./contract.js";

/**
 * Formatting and the small calculations both clients need.
 *
 * In one place because there are two of them. A native app and a web page
 * rendering the same price two ways is the kind of difference nobody
 * notices until a customer sends a screenshot of each.
 */

/**
 * Formats money from cents.
 *
 * Intl rather than a hand rolled template, because the separator, the
 * symbol and its position are different in every locale and a template
 * silently picks one. A German customer reading EUR 1,234.56 knows the
 * page was not written for them.
 */
export function formatMoney(m: Money, locale = "en-GB"): string {
  return new Intl.NumberFormat(locale, {
    style: "currency",
    currency: m.currency,
  }).format(m.cents / 100);
}

/**
 * The saving between two prices, or null when there is none.
 *
 * The percentage is rounded towards zero, matching the server, so the two
 * never disagree about whether a drop is 5%. Rounding up here and down
 * there is how a notification says 5% and the screen it opens says 4%.
 */
export function saving(
  from: Money,
  to: Money,
): { cents: number; percent: number } | null {
  if (from.currency !== to.currency) return null;
  const cents = from.cents - to.cents;
  if (cents <= 0) return null;
  return { cents, percent: Math.floor((cents * 100) / from.cents) };
}

/** Whether a watch has already been notified about. */
export function isNotified(w: Watch): boolean {
  return w.notified_at !== null;
}

/**
 * The y coordinates for a sparkline, as fractions of its height.
 *
 * Returned as fractions rather than pixels so the same numbers draw an
 * SVG on the web and a canvas on the phone. 0 is the bottom.
 *
 * A flat history is the case that breaks a naive version: every value is
 * the same, the range is zero, and dividing by it gives NaN, which in SVG
 * renders as nothing at all and in React Native throws.
 */
export function sparklinePoints(points: readonly PricePoint[]): number[] {
  if (points.length === 0) return [];

  const values = points.map((p) => p.price.cents);
  const min = Math.min(...values);
  const max = Math.max(...values);
  const range = max - min;

  if (range === 0) {
    // A flat line through the middle, which is what a price that has not
    // moved looks like.
    return values.map(() => 0.5);
  }
  return values.map((v) => (v - min) / range);
}

/**
 * A short description of when something happened.
 *
 * Relative up to a week, then a date. "Watching since 23 October" is more
 * use than "watching since 97 days ago", and the crossover is where
 * people stop counting.
 */
export function describeWhen(iso: string, now: Date = new Date(), locale = "en-GB"): string {
  const then = new Date(iso);
  if (Number.isNaN(then.getTime())) return "unknown";

  const seconds = Math.floor((now.getTime() - then.getTime()) / 1000);
  if (seconds < 0) return "just now";
  if (seconds < 60) return "just now";
  if (seconds < 3600) return `${Math.floor(seconds / 60)} minutes ago`;
  if (seconds < 86400) return `${Math.floor(seconds / 3600)} hours ago`;
  if (seconds < 7 * 86400) return `${Math.floor(seconds / 86400)} days ago`;

  return then.toLocaleDateString(locale, { day: "numeric", month: "long" });
}

/** Sorts watches so the ones that have dropped come first. */
export function sortWatches(watches: readonly Watch[]): Watch[] {
  return [...watches].sort((a, b) => {
    const an = isNotified(a) ? 0 : 1;
    const bn = isNotified(b) ? 0 : 1;
    if (an !== bn) return an - bn;
    // Then newest first, and the id breaks the tie so the order does not
    // change between two renders of the same list.
    const at = Date.parse(a.created_at);
    const bt = Date.parse(b.created_at);
    if (at !== bt) return bt - at;
    return a.id.localeCompare(b.id);
  });
}
