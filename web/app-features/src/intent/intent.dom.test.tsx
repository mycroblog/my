// SPDX-License-Identifier: AGPL-3.0-only

// The account a follow intent (#3917) names, looked up as search does (`GET /accounts/lookup` with `resolve`), with the
// reader's relationship to it for its follow button: found, or failed when no server has it, the server takes nothing
// in from others, or the lookup fails.

import { expect, test } from "bun:test";
import { useRemoteAccount } from "@my/app-data";
import { waitFor } from "@testing-library/react";
import { fakeData, renderFeature, type FakeData } from "../test/feature";

/** Every value `useRemoteAccount(acct)` gave as it rendered on `on`'s data, in order. */
function watched(on: FakeData, acct: string | undefined) {
  const seen: ReturnType<typeof useRemoteAccount>[] = [];
  function Watch() {
    seen.push(useRemoteAccount(acct));
    return null;
  }
  renderFeature(on.data, <Watch />);
  return seen;
}

/** The last value of `seen` once `ready` holds of it. */
const last = <T,>(seen: readonly T[], ready: (value: T) => boolean, what: string) =>
  waitFor(() => {
    const value = seen.at(-1);
    if (value === undefined || !ready(value)) throw new Error(`test: ${what} not yet`);
    return value;
  });

for (const acct of ["kiri@far.example", "https://far.example/@kiri"])
  test(`${acct}: looked up with resolve, found, and its relationship read`, async () => {
    const on = fakeData();
    const lookups = on.fake.script("GET /accounts/lookup", {});
    const relationships = on.fake.script("GET /accounts/relationships", {});
    const seen = watched(on, acct);
    expect(seen[0]?.account).toBeUndefined();
    expect(seen[0]?.failed).toBe(false);

    const found = await last(seen, (r) => r.account !== undefined, "the account");
    expect([found.account?.acct, found.failed]).toEqual(["kiri@far.example", false]);
    const asked = lookups.seen[0]?.url.searchParams;
    expect([asked?.get("acct"), asked?.get("resolve")]).toEqual([acct, "true"]);
    await waitFor(() => {
      expect(relationships.seen.flatMap((r) => r.url.searchParams.getAll("id"))).toContain(found.account?.id ?? "");
    });
  });

test("nothing is looked up without an account", async () => {
  const on = fakeData();
  const lookups = on.fake.script("GET /accounts/lookup", {});
  const seen = watched(on, undefined);
  await Bun.sleep(20);
  expect([seen.at(-1)?.account, seen.at(-1)?.failed]).toEqual([undefined, false]);
  expect(lookups.seen).toHaveLength(0);
});

for (const [why, fail] of [
  ["no server has it (404)", undefined],
  [
    "the server takes nothing in (403)",
    { type: "/api/v1/problems/federation-restricted", title: "Forbidden", status: 403 },
  ],
  ["the lookup fails (500)", 500],
  ["the lookup gets no answer", "network"],
] as const)
  test(`failed when ${why}`, async () => {
    const on = fakeData();
    if (fail !== undefined) on.fake.script("GET /accounts/lookup", { fail });
    const seen = watched(on, fail === undefined ? "nobody@far.example" : "kiri@far.example");
    const failed = await last(seen, (r) => r.failed, "the failure");
    expect(failed.account).toBeUndefined();
  });
