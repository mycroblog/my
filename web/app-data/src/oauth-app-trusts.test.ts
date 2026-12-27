// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, onTestFinished, test } from "bun:test";
import { QueryObserver } from "@tanstack/react-query";
import { fakeExternalConfirmation, type FakeOptions } from "@my/e2e/fake";
import type { AppData } from "./app-data";
import type { Confirmation } from "./confirmation";
import {
  createOAuthAppTrust,
  deleteOAuthAppTrust,
  knownTrustOutcome,
  oAuthAppTrustsQuery,
  useOAuthAppTrusts,
  useOAuthAppTrustWrites,
  type CreateOAuthAppTrust,
  type OAuthAppTrustAttempt,
} from "./oauth-app-trusts";
import { fakeData } from "./test/data";
import { probe } from "./test/probe";
import { kindOf, passkeyConfirmation, refusal, settled } from "./test/settings";

const elsewhere: Confirmation = { kind: "external", token: fakeExternalConfirmation };

const request = (more: Partial<CreateOAuthAppTrust> = {}): CreateOAuthAppTrust => ({
  issuer: "https://ci.example/tenants/a",
  subjects: ["system:serviceaccount:news:publisher"],
  claims: [{ name: "cluster", values: ["blue", "green"] }],
  scope: "write:statuses",
  ...more,
});

/** The data of a reader whose first app starts with `appTrusts`, once its trust policies were read. */
async function read(appTrusts: NonNullable<FakeOptions["access"]>["appTrusts"] = ["working"]) {
  const on = fakeData({ access: { appTrusts } });
  const id = on.fake.appId("own", 0);
  await on.data.queryClient.query(oAuthAppTrustsQuery(on.data, id));
  return { ...on, id };
}

/** The trust policies a hook gives now. */
const held = (data: AppData, id: string) => probe(data, () => useOAuthAppTrusts(id)).trusts;
/** The trust policies a screen shown again shows: the cache's while it is not marked, else read again. */
const shown = async (data: AppData, id: string) =>
  (await data.queryClient.query({ ...oAuthAppTrustsQuery(data, id), staleTime: Infinity })).items;

// That a read failed, and its retry, are pinned on a client's render (app-features, settings/apps/trusts.dom.test.tsx).
describe("useOAuthAppTrusts", () => {
  test("is loading until the policies of the app are read, then has them", async () => {
    const on = fakeData({ access: { appTrusts: ["working", "failing"] } });
    const id = on.fake.appId("own", 0);
    expect(probe(on.data, () => useOAuthAppTrusts(id)).status).toBe("loading");

    await on.data.queryClient.query(oAuthAppTrustsQuery(on.data, id));

    expect(probe(on.data, () => useOAuthAppTrusts(id)).status).toBe("read");
    expect(held(on.data, id).map((trust) => trust.id)).toEqual([
      on.fake.appTrustId("working"),
      on.fake.appTrustId("failing"),
    ]);
  });
});

describe("createOAuthAppTrust", () => {
  for (const [what, confirmation, fields] of [
    ["a password", () => Promise.resolve({ kind: "password", password: "demo-password-yuki" }), ["password"]],
    ["a passkey", passkeyConfirmation, ["passkey"]],
    ["a login provider's confirmation", () => Promise.resolve(elsewhere), ["external_confirmation"]],
  ] as const satisfies readonly (readonly [string, (data: AppData) => Promise<Confirmation>, readonly string[]])[])
    test(`sends the policy with ${what} beside it, and the list has it when it is shown again`, async () => {
      const { data, fake, id } = await read();
      const confirmed = await confirmation(data);
      const sent = fake.script("POST /oauth_apps/{id}/trusts");

      await createOAuthAppTrust(data, id, request(), confirmed);

      const [body] = sent.seen.map((s) => s.body);
      expect(sent.seen).toHaveLength(1);
      expect(body).toMatchObject(request());
      expect(Object.keys(body ?? {}).sort()).toEqual(["claims", "issuer", "scope", "subjects", ...fields].sort());
      expect((await shown(data, id)).map((trust) => trust.issuer)).toEqual([
        "https://token.actions.githubusercontent.com",
        "https://ci.example/tenants/a",
      ]);
    });

  for (const [what, more, field] of [
    ["an issuer the server cannot read", { issuer: "https://ci.invalid" }, "issuer"],
    ["no sub", { subjects: [] }, "subjects"],
    ["a claim the server checks itself", { claims: [{ name: "aud", values: ["a"] }] }, "claims"],
    ["a scope the app lacks", { scope: "admin" }, "scope"],
  ] as const satisfies readonly (readonly [string, Partial<CreateOAuthAppTrust>, string])[])
    test(`rejects with the field ${field} for ${what}, and the list is as it was`, async () => {
      const { data, id } = await read();

      const refused = await refusal(createOAuthAppTrust(data, id, request(more), elsewhere));

      expect([refused.problem.status, refused.problem.field]).toEqual([422, field]);
      expect(await shown(data, id)).toHaveLength(1);
    });

  // The app got its tenth policy elsewhere after its list was read here: the reader has to see them.
  test("reads the list again when the app already has as many as it can", async () => {
    const { data, fake, id } = await read("full");
    const asked = fake.script("GET /oauth_apps/{id}/trusts");

    const refused = await refusal(createOAuthAppTrust(data, id, request(), elsewhere));

    expect(kindOf(refused)).toBe("too-many-oauth-app-trusts");
    expect(await shown(data, id)).toHaveLength(10);
    expect(asked.seen).toHaveLength(1);
  });

  test("through the hook, is the same write bound to the session", async () => {
    const { data, id } = await read([]);

    await probe(data, useOAuthAppTrustWrites).create(id, request(), elsewhere);

    expect(await shown(data, id)).toHaveLength(1);
  });
});

describe("deleteOAuthAppTrust", () => {
  test("deletes the policy, and the list is without it when it is shown again", async () => {
    const { data, fake, id } = await read(["working", "unused"]);

    await deleteOAuthAppTrust(data, id, fake.appTrustId("working"));

    expect((await shown(data, id)).map((trust) => trust.id)).toEqual([fake.appTrustId("unused")]);
  });

  test("through the hook, is the same write bound to the session", async () => {
    const { data, fake, id } = await read();

    await probe(data, useOAuthAppTrustWrites).remove(id, fake.appTrustId("working"));

    expect(await shown(data, id)).toEqual([]);
  });
});

for (const [what, route, write] of [
  [
    "createOAuthAppTrust",
    "POST /oauth_apps/{id}/trusts",
    (data: AppData, id: string) => createOAuthAppTrust(data, id, request(), elsewhere),
  ],
  [
    "deleteOAuthAppTrust",
    "DELETE /oauth_apps/{id}/trusts/{trust_id}",
    (data: AppData, id: string, trust: string) => deleteOAuthAppTrust(data, id, trust),
  ],
] as const)
  test(`${what} reads a list on the screen again, once, after the server answered the write`, async () => {
    const { data, fake, id } = await read();
    onTestFinished(new QueryObserver(data.queryClient, oAuthAppTrustsQuery(data, id)).subscribe(() => undefined));
    await settled(data);
    const sent = fake.script(route, { hold: "response" });
    const asked = fake.script("GET /oauth_apps/{id}/trusts");

    const writing = write(data, id, fake.appTrustId("working"));
    await sent.served();
    await new Promise((turn) => setTimeout(turn, 0));
    expect(asked.seen).toHaveLength(0);
    sent.release();
    await writing;
    await asked.arrived();
    await settled(data);

    expect(asked.seen).toHaveLength(1);
  });

test("knownTrustOutcome is the outcome of the specification, and undefined for one it does not have", () => {
  const attempt = (outcome: string) =>
    // An outcome a newer server may send, which no type of this client has.
    ({ outcome, subject: "s", attempted_at: "2026-12-01T00:00:00Z" }) as OAuthAppTrustAttempt;

  for (const outcome of ["issued", "type", "audience", "lifetime", "subject", "claim", "scope"] as const)
    expect(knownTrustOutcome(attempt(outcome))).toBe(outcome);
  for (const outcome of ["revoked", "", "toString", "constructor"])
    expect(knownTrustOutcome(attempt(outcome))).toBeUndefined();
});
