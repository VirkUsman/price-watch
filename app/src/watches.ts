import type {
  CreateWatchRequest,
  ErrorResponse,
  HistoryResponse,
  Threshold,
  Watch,
  WatchListResponse,
} from "./contract.js";

/**
 * The client both front ends use.
 *
 * It takes a fetch rather than reaching for a global one, which is what
 * lets the tests run with no server and lets React Native supply its own.
 */

export class WatchApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message);
    this.name = "WatchApiError";
  }
}

export interface WatchApiOptions {
  baseUrl: string;
  personId: string;
  fetch?: typeof globalThis.fetch;
}

export class WatchApi {
  private readonly baseUrl: string;
  private readonly doFetch: typeof globalThis.fetch;

  constructor(private readonly opts: WatchApiOptions) {
    this.baseUrl = opts.baseUrl.replace(/\/+$/, "");
    this.doFetch = opts.fetch ?? globalThis.fetch;
  }

  async list(signal?: AbortSignal): Promise<Watch[]> {
    const body = await this.send<WatchListResponse>("GET", "/v1/watches", undefined, signal);
    // The server promises an array and the type says it can be null,
    // because a Go nil slice encodes as null and a server written in a
    // hurry will send one. Defending here costs one line.
    return body.watches ?? [];
  }

  async create(
    listingId: string,
    threshold?: Threshold,
    signal?: AbortSignal,
  ): Promise<Watch> {
    const req: CreateWatchRequest = {
      listing_id: listingId,
      threshold: threshold ?? null,
    };
    return this.send<Watch>("POST", "/v1/watches", req, signal);
  }

  async remove(watchId: string, signal?: AbortSignal): Promise<void> {
    await this.send<void>("DELETE", `/v1/watches/${encodeURIComponent(watchId)}`, undefined, signal);
  }

  async history(listingId: string, signal?: AbortSignal): Promise<HistoryResponse> {
    return this.send<HistoryResponse>(
      "GET",
      `/v1/listings/${encodeURIComponent(listingId)}/history`,
      undefined,
      signal,
    );
  }

  private async send<T>(
    method: string,
    path: string,
    body?: unknown,
    signal?: AbortSignal,
  ): Promise<T> {
    const res = await this.doFetch(`${this.baseUrl}${path}`, {
      method,
      headers: {
        accept: "application/json",
        "x-person-id": this.opts.personId,
        ...(body !== undefined ? { "content-type": "application/json" } : {}),
      },
      ...(body !== undefined ? { body: JSON.stringify(body) } : {}),
      ...(signal ? { signal } : {}),
    });

    if (res.status === 204) return undefined as T;

    const text = await res.text();
    const parsed: unknown = text ? JSON.parse(text) : undefined;

    if (!res.ok) {
      const err = parsed as ErrorResponse | undefined;
      throw new WatchApiError(
        res.status,
        err?.code ?? "unknown",
        err?.error ?? `request failed with ${res.status}`,
      );
    }
    return parsed as T;
  }
}
