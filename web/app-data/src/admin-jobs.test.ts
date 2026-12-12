// SPDX-License-Identifier: AGPL-3.0-only

// The deletion of failed jobs as data (#4069, ADR-0004 §8): a clear repeats its request with the `failed_before` the
// server answered first, so that a job that fails meanwhile is left, until the server says that no more are left; it
// counts what is gone, and a failure partway leaves what the requests before it deleted. What the screens do with it is
// the app's operations-actions.dom.test.tsx's.

import { expect, test } from "bun:test";
import { clearDeadAdminJobs, deleteAdminJob } from "./admin-jobs";
import { fakeData } from "./test/data";

type Data = ReturnType<typeof fakeData>["data"];

/** The types of the failed jobs the server holds, the latest to fail first. */
async function failed(data: Data): Promise<string[]> {
  const { data: page } = await data.api.GET("/admin/jobs", { params: { query: { state: "dead" } } });
  return (page?.items ?? []).map((job) => job.type);
}

/** What a promise rejects with; a promise that resolves fails the test. */
const rejection = (promise: Promise<unknown>) =>
  promise.then(
    () => {
      throw new Error("test: the promise resolved");
    },
    (error: unknown) => error,
  );

for (const type of [undefined, "federation.deliver"])
  test(`a clear of ${type ?? "every type"} repeats the failed_before of the answer while there is more`, async () => {
    const { fake, data } = fakeData({ viewer: "hana" });
    // A time of the server's that no clock of the client's gives, and a third request the fake's jobs do not need.
    const before = new Date(Date.now() - 60_000).toISOString();
    let answers = 0;
    const cleared = fake.script("DELETE /admin/jobs", {
      change: (body) => {
        answers += 1;
        return { ...body, failed_before: before, more: answers < 3 };
      },
    });

    const count = await clearDeadAdminJobs(data, type);

    expect(count).toBe(type === undefined ? 3 : 1);
    expect(cleared.seen.map(({ url }) => Object.fromEntries(url.searchParams))).toEqual(
      [{}, { failed_before: before }, { failed_before: before }].map((more) => ({
        state: "dead",
        ...(type === undefined ? {} : { type }),
        ...more,
      })),
    );
    expect(await failed(data)).toEqual(type === undefined ? [] : ["notification.email", "media.process"]);
  });

test("a clear tells how many are gone after each request", async () => {
  const { data } = fakeData({ viewer: "hana" });
  const told: number[] = [];
  const count = await clearDeadAdminJobs(data, undefined, (deleted) => {
    told.push(deleted);
  });
  expect(count).toBe(3);
  expect(told).toEqual([2, 3]);
});

test("a clear with no failed job sends one request and counts none", async () => {
  const { fake, data } = fakeData({ viewer: "hana", operations: "none" });
  const cleared = fake.script("DELETE /admin/jobs");
  const count = await clearDeadAdminJobs(data, undefined);
  expect(count).toBe(0);
  expect(cleared.seen).toHaveLength(1);
});

test("a clear that fails partway rejects, sends no more, and leaves what was not deleted", async () => {
  const { fake, data } = fakeData({ viewer: "hana" });
  const cleared = fake.script("DELETE /admin/jobs", { change: (body) => body, times: 1 });
  fake.script("DELETE /admin/jobs", { fail: 500 });
  const told: number[] = [];

  const error = await rejection(
    clearDeadAdminJobs(data, undefined, (deleted) => {
      told.push(deleted);
    }),
  );

  expect(error).toBeInstanceOf(Error);
  expect(told).toEqual([2]);
  expect(cleared.seen).toHaveLength(2);
  expect(await failed(data)).toEqual(["federation.deliver"]);
});

test("deleting one failed job deletes it alone, and a job that is not failed is refused", async () => {
  const { fake, data } = fakeData({ viewer: "hana" });
  await deleteAdminJob(data, fake.operations.id("job:dead-email"));
  expect(await failed(data)).toEqual(["federation.deliver", "media.process"]);

  const id = fake.operations.id("job:queued");
  expect(await rejection(deleteAdminJob(data, id))).toBeInstanceOf(Error);
  const { data: queued } = await data.api.GET("/admin/jobs/{id}", { params: { path: { id } } });
  expect(queued?.state).toBe("queued");
});
