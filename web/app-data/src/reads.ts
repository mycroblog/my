// SPDX-License-Identifier: AGPL-3.0-only
// Where the reads of a screen are, as one status: a settings screen shows its sections once every read it shows has
// answered, and until then one notice, that they load or that one could not be read, with the way to try again.
// A read that failed stays failed, as a screen shows it, while the reader's Try again reads it again.

import { useState } from "react";

/** What a query says of its failures and its fetch (a query's result). */
type Retried = {
  readonly status: "pending" | "error" | "success";
  readonly isFetching: boolean;
  readonly isFetchedAfterMount: boolean;
};

/**
 * Whether the read of `query`, which failed on this screen, is asked again (the reader's Try again), from the press
 * until that read ends, whether it fails again or not. TanStack Query sets a read that holds nothing back to `pending`,
 * its error gone, while it fetches again, and the screen still shows it failed: a read that answered since the screen
 * mounted, with nothing to show, failed. A read that failed before (in a route's loader) and is fetched as the screen
 * mounts loads.
 */
export function retryingOf(query: Retried): boolean {
  return query.isFetching && query.status !== "success" && query.isFetchedAfterMount;
}

/** The status of `query`, as a screen shows it: `error` while the read that failed is asked again (`retryingOf`). */
export function statusOf(query: Retried): "pending" | "error" | "success" {
  return retryingOf(query) ? "error" : query.status;
}

/**
 * The failure of `query` (a ProblemError or a NetworkError of mykit, which openapi-react-query types as the problem's
 * body), or null; kept while the read that failed is asked again (`retryingOf`), which clears it in the query.
 */
export function useKeptError(query: Retried & { readonly error: unknown }): Error | null {
  const error = query.error as Error | null;
  const [kept, setKept] = useState(error);
  if (error !== null && error !== kept) setKept(error);
  return error ?? (retryingOf(query) ? kept : null);
}

/** What a read says of where it is (a query's result). */
type Read = Retried & {
  readonly data: unknown;
  readonly refetch: () => unknown;
};

/**
 * Where the reads of a screen are, the way to read again those that failed, and whether one that failed is read again
 * (`retrying`, `retryingOf`), during which `status` is `loading`.
 */
export type ScreenRead = { status: "loading" | "failed" | "read"; retry: () => void; retrying: boolean };

/**
 * Where `reads` are, as one: `read` once the server answered them all, `failed` when it did not answer one, with
 * `retry`, which reads again those that failed, and `loading` until then. What was read stays read: a later read of
 * it that fails leaves the screen what it had.
 */
export function readOf(reads: readonly Read[]): ScreenRead {
  return {
    status: reads.every((read) => read.data !== undefined)
      ? "read"
      : reads.some((read) => read.status === "error" && !read.isFetching)
        ? "failed"
        : "loading",
    retry: () => {
      for (const read of reads) if (read.status === "error") void read.refetch();
    },
    retrying: reads.some((read) => read.data === undefined && retryingOf(read)),
  };
}
