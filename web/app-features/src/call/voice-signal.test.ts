// SPDX-License-Identifier: AGPL-3.0-only

// The signals of P2P between the call's audio and the server (ADR-0101 §4): `candidates` carried both ways, and a
// signal the server refuses for too many (429) given back to the audio as SignalThrottled with the server's wait.

import { afterEach, beforeEach, expect, test } from "bun:test";
import { createAppData } from "@my/app-data";
import { createFakeApi, fakeOrigin } from "@my/e2e/fake";
import { SignalThrottled, type OutgoingSignal } from "@my/rtc";
import { createClient } from "@mycroblog/mykit";
import { fakeCallRuntime, type FakeCallRuntime } from "../test/call";
import { currentCall, joinCall, runCallsOn } from "./calls";

let on: FakeCallRuntime;
let restore: () => void;

beforeEach(() => {
  on = fakeCallRuntime();
  restore = runCallsOn(on.runtime);
});

afterEach(async () => {
  await currentCall()
    ?.leave()
    .catch(() => undefined);
  currentCall()?.unload();
  restore();
});

/** The reader in the fake's first room, on a server whose signals answer as `refuse` says (the fake's by default). */
async function joined(refuse: () => Response | null = () => null) {
  const fake = createFakeApi();
  const api = createClient({
    server: fakeOrigin,
    retry: { disabled: true },
    fetch: (request) => {
      if (request.method === "POST" && new URL(request.url).pathname.endsWith("/signals")) {
        const refused = refuse();
        if (refused !== null) return Promise.resolve(refused);
      }
      return fake.serve(request);
    },
  });
  const data = createAppData(api);
  await joinCall(data, fake.voice.roomId(0));
  await on.clock.advance(0);
  const session = on.sessions.at(-1);
  const send = session?.options.signaling?.send;
  if (session === undefined || send === undefined) throw new Error("the call made no P2P session");
  return { fake, session, send };
}

/** What `promise` rejected with, or undefined when it resolved. */
function rejection(promise: Promise<unknown>): Promise<unknown> {
  return promise.then(
    () => undefined,
    (error: unknown) => error,
  );
}

/** A problem answer of `status`, with the headers given. */
function problem(status: number, headers: Record<string, string> = {}): Response {
  return new Response(JSON.stringify({ type: "about:blank", title: "Refused", status }), {
    status,
    headers: { "Content-Type": "application/problem+json", ...headers },
  });
}

const batch: OutgoingSignal = {
  to: "other-session",
  kind: "candidate",
  candidates: ['{"candidate":"a"}', '{"candidate":"b"}'],
};

test("a batch of candidates goes to the server as `candidates`, in order", async () => {
  const { fake, send } = await joined();
  const signals = fake.script("POST /voice/rooms/{id}/signals", {});
  await send(batch);
  expect(signals.seen).toHaveLength(1);
  expect(signals.seen[0]?.body).toMatchObject({ to: "other-session", kind: "candidate", candidates: batch.candidates });
});

test("a signal refused for too many rejects with SignalThrottled and the server's Retry-After", async () => {
  const { send } = await joined(() => problem(429, { "Retry-After": "2" }));
  const error = await rejection(send(batch));
  expect(error).toBeInstanceOf(SignalThrottled);
  expect((error as SignalThrottled).waitMs).toBe(2_000);
});

test("a signal refused otherwise rejects as it is, not as SignalThrottled", async () => {
  const { send } = await joined(() => problem(422));
  const error = await rejection(send(batch));
  expect(error).toBeInstanceOf(Error);
  expect(error).not.toBeInstanceOf(SignalThrottled);
});

test("the candidates of a signal on the stream go to the audio, in order", async () => {
  const { fake, session } = await joined();
  fake.voice.send({
    event: "signal",
    data: { from: "other-session", kind: "candidate", candidates: ['{"candidate":"a"}', '{"candidate":"b"}'] },
  });
  await on.clock.advance(0);
  expect(session.signals.at(-1)).toMatchObject({
    from: "other-session",
    kind: "candidate",
    candidates: ['{"candidate":"a"}', '{"candidate":"b"}'],
  });
});
