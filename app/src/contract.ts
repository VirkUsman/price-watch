// Generated from the Go types in server/internal/watch.
// Do not edit. Run: go run ./server/cmd/contract > app/src/contract.ts
//
// Two hand written copies of one contract stay in step for about a
// month. The way they stop is a field renamed on the server and still
// read by the app, which typechecks on both sides and is undefined at
// runtime.

export interface Money {
  cents: number;
  currency: string;
}

export interface Threshold {
  percent: number;
  min_cents: number;
}

export interface Watch {
  id: string;
  person_id: string;
  listing_id: string;
  price_at_watch: Money;
  threshold: Threshold;
  created_at: string;
  notified_at: string | null;
}

export interface PricePoint {
  at: string;
  price: Money;
}

export interface Drop {
  watch_id: string;
  listing_id: string;
  person_id: string;
  from: Money;
  to: Money;
  percent: number;
  cents: number;
}

export interface CreateWatchRequest {
  listing_id: string;
  threshold: Threshold | null;
}

export interface WatchListResponse {
  watches: Watch[] | null;
}

export interface HistoryResponse {
  listing_id: string;
  points: PricePoint[] | null;
  lowest: PricePoint | null;
}

export interface ErrorResponse {
  error: string;
  code: string;
}

