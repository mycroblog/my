// SPDX-License-Identifier: AGPL-3.0-only

// How sure the lab is that a measure grew (judge.ts): a one-sided permutation test of the rank sum (Mann-Whitney) of
// two samples measured on the same machine, interleaved. Under no change, which side a run belongs to is chance, so
// the share of the ways to split the pooled runs into two sides as large as these whose ranks add up to at least the
// observed side's is the chance of seeing it with no change (p). Ranks, tied values sharing the mean of theirs, and
// not the medians: a measure that comes in steps (an interaction is timed by frames) ties often, and a difference of
// medians would then be too coarse to tell anything. Exact over every split while there are few enough; otherwise
// from a fixed number of splits drawn with a seeded generator, so that a report is reproducible.

/** The most splits counted one by one; past it they are drawn. */
const exactLimit = 200_000;
/** How many splits are drawn past exactLimit. */
const drawn = 50_000;

/** n choose k. */
function choose(n: number, k: number): number {
  let r = 1;
  for (let i = 1; i <= k; i++) r = (r * (n - k + i)) / i;
  return Math.round(r);
}

/** A generator of numbers in [0, 1) from `seed` (mulberry32): the same seed, the same numbers. */
function seeded(seed: number): () => number {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

/** The rank of each value of `values` among them, from 1, tied values sharing the mean of their ranks. */
function ranks(values: readonly number[]): number[] {
  const order = values.map((v, i) => [v, i] as const).sort((a, b) => a[0] - b[0]);
  const result = new Array<number>(values.length).fill(0);
  for (let start = 0; start < order.length;) {
    let end = start;
    while (end + 1 < order.length && order[end + 1]?.[0] === order[start]?.[0]) end++;
    const shared = (start + end) / 2 + 1;
    for (let i = start; i <= end; i++) result[order[i]?.[1] as number] = shared;
    start = end + 1;
  }
  return result;
}

const rankSum = (rank: readonly number[], picked: readonly boolean[]): number =>
  rank.reduce((sum, r, i) => (picked[i] ? sum + r : sum), 0);

/**
 * The chance, with no change, of the values of `after` ranking at least as high among both sides' as they do: small
 * when `after` is surely larger. 1 when either side has no value.
 */
export function pLarger(after: readonly number[], before: readonly number[]): number {
  if (after.length === 0 || before.length === 0) return 1;
  const pooled = [...after, ...before];
  const n = pooled.length;
  const k = after.length;
  const rank = ranks(pooled);
  // A tolerance, so that a split whose sum equals the observed one but for a rounding error counts.
  const observed = rank.slice(0, k).reduce((a, b) => a + b, 0) - 1e-9;
  if (choose(n, k) <= exactLimit) {
    let atLeast = 0;
    let all = 0;
    const picked = new Array<boolean>(n).fill(false);
    const walk = (from: number, left: number) => {
      if (left === 0) {
        all++;
        if (rankSum(rank, picked) >= observed) atLeast++;
        return;
      }
      for (let i = from; i <= n - left; i++) {
        picked[i] = true;
        walk(i + 1, left - 1);
        picked[i] = false;
      }
    };
    walk(0, k);
    return atLeast / all;
  }
  const random = seeded(n * 7919 + k);
  let atLeast = 1;
  for (let draw = 0; draw < drawn; draw++) {
    const order = pooled.map((_, i) => i);
    for (let i = n - 1; i > 0; i--) {
      const j = Math.floor(random() * (i + 1));
      [order[i], order[j]] = [order[j] as number, order[i] as number];
    }
    const picked = new Array<boolean>(n).fill(false);
    for (const i of order.slice(0, k)) picked[i] = true;
    if (rankSum(rank, picked) >= observed) atLeast++;
  }
  return atLeast / (drawn + 1);
}
