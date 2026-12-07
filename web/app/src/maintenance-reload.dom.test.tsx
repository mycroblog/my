// SPDX-License-Identifier: AGPL-3.0-only

// The load of the app anew once a maintenance it showed has ended (ADR-0088 §10, ADR-0028 §13): at once when nothing
// keeps it; not while a write of the reader is on its way; not while they are in a call, but once they leave it; and
// then not while they type, but once they leave the field. The watch's asking of the health is app-data's test
// (web/app-data/src/server.test.ts); here the test ends the maintenance and asks the health by hand.

import { createAppData, watchServer, type ServerWatchOptions } from "@my/app-data";
import { createFakeApi, fakeOrigin, type FakeApi } from "@my/e2e/fake";
import { createClient } from "@mycroblog/mykit";
import { screen, waitFor, within } from "@testing-library/react";
import { expect, onTestFinished, spyOn, test } from "bun:test";
import { main, renderApp, type TestApp } from "./test/app";
import { callsOnFakes, type FakeCalls } from "./test/call";
import { newPost } from "./test/composer";
import { feedOf } from "./test/posts";
import type { FakeApp } from "./test/server";

/** A page the reader never leaves nor comes back to: the test asks the health itself. */
const stillPage: NonNullable<ServerWatchOptions["page"]> = { visible: () => true, watchReturn: () => () => {} };

/**
 * A server the test puts under maintenance and takes out of it, the app's data on it through a watch that asks the
 * health only when the test does, and the loads of the page the app asked of the browser, which none makes here.
 */
function maintainedServer(up: FakeApi = createFakeApi()) {
  const down = createFakeApi({ maintenance: true });
  const s = { maintained: false };
  const fetch = (request: Request): Promise<Response> => (s.maintained ? down : up).serve(request);
  const watch = watchServer({ server: fakeOrigin, fetch, recheckMs: 3_600_000, followDevice: false, page: stillPage });
  const data = createAppData(
    createClient({ server: fakeOrigin, retry: { disabled: true }, fetch: watch.fetch }),
    undefined,
    watch,
  );
  const on: FakeApp = {
    fake: up,
    watch,
    data: { ...data, connection: { server: fakeOrigin, fetch: watch.fetch } },
    visitor: false,
  };
  const reload = spyOn(location, "reload").mockImplementation(() => {});
  onTestFinished(() => {
    reload.mockRestore();
  });
  return {
    on,
    /** How many times the app loaded the page anew. */
    reloads: () => reload.mock.calls.length,
    /** Starts the maintenance, as the app's next request finds it, and waits for its page. */
    start: async () => {
      s.maintained = true;
      await watch.fetch(new Request(`${fakeOrigin}/api/v1/timelines/home`)).catch(() => undefined);
      await screen.findByRole("heading", { name: "Under maintenance" });
    },
    /** Ends the maintenance, as the next check of the health finds it. */
    end: async () => {
      s.maintained = false;
      await watch.check();
    },
  };
}

type MaintainedServer = ReturnType<typeof maintainedServer>;

/** Lets what is on its way settle: the promises, the fake's answers, React's effects. */
async function settle(): Promise<void> {
  for (let i = 0; i < 10; i++) await new Promise((resolve) => setTimeout(resolve, 0));
}

/** Waits until the app has loaded the page anew, once. */
const reloaded = (server: MaintainedServer) =>
  waitFor(() => {
    expect(server.reloads()).toBe(1);
  });

/** The reader in a room of the fake, joined as the room's Join does, as a listener. */
async function inCall(calls: FakeCalls): Promise<{ app: TestApp; server: MaintainedServer }> {
  const up = createFakeApi();
  const server = maintainedServer(up);
  const app = await renderApp(`/voice/${up.voice.roomId(0)}`, { on: server.on });
  await app.user.click(await main().findByRole("button", { name: "Join" }));
  await calls.clock.advance(0);
  await screen.findByRole("toolbar", { name: "Room controls" });
  return { app, server };
}

test("the end of the maintenance loads the app anew at once when nothing keeps it", async () => {
  const server = maintainedServer();
  await renderApp("/", { on: server.on });
  await server.start();
  await settle();
  expect(server.reloads()).toBe(0);
  await server.end();
  await reloaded(server);
});

test("a write on its way keeps the app from loading anew until it is done", async () => {
  const server = maintainedServer();
  const app = await renderApp("/", { on: server.on });
  const post = within(await feedOf("Home timeline")).getAllByRole("article")[0];
  if (post === undefined) throw new Error("test: the home timeline is empty");
  const favourite = app.fake.script("POST /statuses/{id}/favourite", { hold: "request" });
  await app.user.click(within(post).getByRole("button", { name: "Favourite" }));
  await favourite.arrived();
  await server.start();
  await server.end();
  await settle();
  expect(server.reloads()).toBe(0);
  favourite.release();
  await favourite.served();
  await reloaded(server);
});

test("a call keeps the app from loading anew until the reader leaves it", async () => {
  const calls = callsOnFakes();
  const { app, server } = await inCall(calls);
  await server.start();
  await server.end();
  await settle();
  expect(server.reloads()).toBe(0);
  const controls = await screen.findByRole("toolbar", { name: "Room controls" });
  await app.user.click(within(controls).getByRole("button", { name: "Leave" }));
  await calls.clock.advance(0);
  await reloaded(server);
});

test("the reader typing when the call ends keeps the app from loading anew until they leave the field", async () => {
  const calls = callsOnFakes();
  const { app, server } = await inCall(calls);
  await server.start();
  await server.end();
  await settle();
  // The shell is back, and the reader writes a new post while still in the call.
  const { text: field } = await newPost(app);
  await app.user.click(field);
  app.fake.voice.send({ event: "ended", data: { reason: "host" } });
  await calls.clock.advance(0);
  await waitFor(() => {
    expect(app.fake.voice.joined()).toBeNull();
  });
  await settle();
  expect(server.reloads()).toBe(0);
  field.blur();
  await reloaded(server);
});
