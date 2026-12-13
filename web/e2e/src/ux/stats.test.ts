// SPDX-License-Identifier: AGPL-3.0-only

// How sure the lab is that a measure grew (stats.ts): the chance of the runs of one side ranking so high when which
// side each run belongs to is chance.

import { describe, expect, test } from "bun:test";
import { pLarger } from "./stats";

describe("pLarger", () => {
  test("every run of one side larger than every run of the other is the least likely split", () => {
    // 8 and 8 runs: 12870 splits, and only the observed one puts the 8 largest on the larger side.
    const before = [100, 102, 98, 101, 99, 103, 97, 100];
    const after = before.map((v) => v + 50);
    expect(pLarger(after, before)).toBeCloseTo(1 / 12870, 8);
  });

  test("two samples from the same values are far from sure", () => {
    const runs = [100, 140, 90, 120, 110, 95, 130, 105];
    const half = (from: number) => runs.filter((_, i) => i % 2 === from);
    expect(pLarger(half(0), half(1))).toBeGreaterThan(0.1);
  });

  test("a smaller side is never surely larger", () => {
    expect(pLarger([10, 11, 12], [50, 51, 52])).toBe(1);
  });

  test("tied values share their ranks, so that a measure in steps is still told apart", () => {
    // Every interaction of one side 96 ms, of the other 40 ms (none heard): as sure as any 8 and 8 runs can be.
    expect(pLarger(new Array<number>(8).fill(96), new Array<number>(8).fill(40))).toBeCloseTo(1 / 12870, 8);
    // The same values on both sides: no sign of a change.
    expect(pLarger(new Array<number>(8).fill(96), new Array<number>(8).fill(96))).toBe(1);
  });

  test("a side with no value is never surely larger", () => {
    expect(pLarger([], [1, 2, 3])).toBe(1);
    expect(pLarger([1, 2, 3], [])).toBe(1);
  });

  test("past the splits it counts one by one, it draws them, the same each time", () => {
    // 12 and 12 runs: 2.7 million splits.
    const before = Array.from({ length: 12 }, (_, i) => 100 + (i % 5));
    const after = before.map((v) => v + 30);
    const p = pLarger(after, before);
    expect(p).toBeLessThan(0.001);
    expect(pLarger(after, before)).toBe(p);
  });
});
