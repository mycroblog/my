// SPDX-License-Identifier: AGPL-3.0-only

// The trust policies of the reader's app (#4276, ADR-0090 §20) where they are read and deleted: the section of the
// app's screen lists them with their state, their last token and the way to each, and to a new one while the app has
// room and works; and a policy's own screen says what it accepts and what became of each job, with the fix of the
// latest refusal at its top and the value it expects to copy, and deletes it once asked. The rules of the state and
// the name are trust-words.test.ts's, the form of a new policy trust-form.dom.test.tsx's.

import type { OAuthAppTrust, OAuthAppTrustAttempt } from "@my/app-data";
import { settingsFindings } from "@my/design-system/test/settings";
import { fakeOrigin, type FakeAppTrust, type FakeAppTrusts } from "@my/e2e/fake";
import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, test } from "bun:test";
import { alerts, clipboard, said } from "../../test/apps";
import {
  atRest,
  buttonsOf,
  closed,
  offered,
  removedElsewhere,
  rows,
  section,
  sections,
  words,
} from "../../test/security";
import { settingsOn, type Given } from "../../test/settings";
import { heldTrusts, morningBot } from "../../test/trusts";
import { OwnApp } from "./app";
import { AppTrustScreen } from "./trust";

const title = "OIDC trust policies";
/** The reader's app the administrators disabled, by its place in the fake's list. */
const disabled = 2;

/** When `iso` was, as the settings write a moment in English, each space as one. */
const momentOf = (iso: string) =>
  new Intl.DateTimeFormat("en", {
    year: "numeric",
    month: "short",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
  })
    .format(new Date(iso))
    .replace(/\s+/g, " ");

/** The screen of the reader's app at `index`, whose apps start with `appTrusts`, once its reads were answered or failed. */
async function app(appTrusts: FakeAppTrusts, index = morningBot, given: Given = {}) {
  let id = "";
  const on = await settingsOn({ appTrusts }, (address) => <OwnApp id={id} {...address} />, {
    ...given,
    before: (server) => {
      id = server.fake.appId("own", index);
      given.before?.(server);
    },
  });
  await screen.findByRole("region", { name: "Credentials" });
  if (appTrusts !== "unanswered") await atRest(on);
  return { ...on, id };
}

/** The way to a new policy, which the section offers while the app can have one. */
const adds = () => screen.queryAllByRole("link", { name: "Add a trust policy" });

describe("the section of the app's screen", () => {
  test("lists each policy by its place on GitHub or its sub, with its state, its issuer, its scopes and its last token, and leads to it", async () => {
    const { fake, id } = await app(["working", "failing", "unused", "mistaken"]);
    const [working, failing] = await heldTrusts(fake, id);

    expect(sections()).toContain(`${title} 4`);
    const to = (key: FakeAppTrust) => `/settings/apps/${id}/trusts/${fake.appTrustId(key)}`;
    const last = (trust: OAuthAppTrust | undefined) => `Last token issued ${momentOf(trust?.last_issued_at ?? "")}`;
    expect(rows(title).map(({ says, leads }) => [says, leads])).toEqual([
      [
        `mycroblog/infra · branch main Token issued GitHub Actions Scopes: write:statuses ${last(working)}`,
        to("working"),
      ],
      [
        `mycroblog/my · environment production Refused GitHub Actions Scopes: write:statuses ${last(failing)}`,
        to("failing"),
      ],
      [
        "system:serviceaccount:announcements:publisher Not used yet oidc.cluster.example.net/tenants/production Scopes: read write:statuses",
        to("unused"),
      ],
      ["mycroblog/website · branch main Refused GitHub Actions Scopes: write:statuses", to("mistaken")],
    ]);
    expect(adds().map((link) => link.getAttribute("href"))).toEqual([`/settings/apps/${id}/trusts/new`]);
    expect(settingsFindings(document.body)).toEqual([]);
  });

  test("with no policy, says so, and offers to add one", async () => {
    const { id } = await app([]);

    expect(words(section(title))).toContain("No trust policies yet.");
    expect(adds().map((link) => link.getAttribute("href"))).toEqual([`/settings/apps/${id}/trusts/new`]);
  });

  test("with ten, the most an app has, says so and offers no other", async () => {
    await app("full");

    expect(rows(title)).toHaveLength(10);
    expect(adds()).toHaveLength(0);
    expect(words(section(title))).toMatch(/\b10\b.*\bDelete one\b/);
  });

  test("while they are read, says so, and offers no way to add one", async () => {
    await app("unanswered");

    expect(said()).toEqual(["Loading the trust policies…"]);
    expect(adds()).toHaveLength(0);
  });

  test("when they could not be read, says so, and Try again reads them", async () => {
    const { user } = await app(["working"], morningBot, {
      before: ({ fake }) => {
        fake.script("GET /oauth_apps/{id}/trusts", { fail: 500, times: 1 });
      },
    });
    const failed = within(section(title)).getByRole("alert");
    expect(words(failed)).toContain("The trust policies could not be loaded.");
    expect(adds()).toHaveLength(0);

    await user.click(within(failed).getByRole("button", { name: "Try again" }));

    await waitFor(() => {
      if (rows(title).length === 0) throw new Error("test: the policies are not listed yet");
    });
    expect(alerts()).toEqual([]);
  });

  test("of an app the administrators disabled, lists its policies and offers no new one; without a policy there is no section", async () => {
    await app(["working"], disabled);

    expect(rows(title)).toHaveLength(1);
    expect(adds()).toHaveLength(0);
  });

  test("of a disabled app without a policy, is not there", async () => {
    await app([], disabled);

    expect(sections()).not.toContain(title);
  });
});

/** What the fake answers of the list, changed to a policy with `attempts`, newest first. */
const withAttempts = (
  attempts: readonly Partial<OAuthAppTrustAttempt>[],
  change: (trust: OAuthAppTrust) => OAuthAppTrust = (trust) => trust,
): Given => ({
  before: ({ fake }) => {
    fake.script("GET /oauth_apps/{id}/trusts", {
      change: (list) => ({
        ...list,
        items: list.items.map((trust) =>
          change({
            ...trust,
            attempts: attempts.map((attempt) => ({
              outcome: "issued",
              subject: trust.subjects[0] ?? "",
              attempted_at: trust.created_at,
              ...attempt,
            })),
          }),
        ),
      }),
    });
  },
});

/** The screen of the policy `key` of the reader's first app, or the address of one the app has not. */
async function policy(key: FakeAppTrust | "missing", given: Given = {}) {
  let id = "";
  let trustId = "";
  const on = await settingsOn(
    { appTrusts: key === "missing" ? [] : [key] },
    (address) => <AppTrustScreen id={id} trustId={trustId} {...address} />,
    {
      ...given,
      before: (server) => {
        id = server.fake.appId("own", morningBot);
        trustId = server.fake.appTrustId(key === "missing" ? "working" : key);
        given.before?.(server);
      },
    },
  );
  await (key === "missing" ? screen.findByRole("alert") : screen.findByRole("region", { name: "Latest attempts" }));
  await atRest(on);
  return { ...on, id, trustId };
}

/** The attempts of the screen, newest first, each as a reader reads it. */
const attempts = () => rows("Latest attempts").map(({ says }) => says);
/** The section at the top that says what to fix, by its title; none while the policy works. */
const refused = () => sections().filter((name) => name.startsWith("Refused"));

describe("a policy's screen", () => {
  test("says what the policy accepts, gives and when it last did, and keeps the rules of a settings screen (ADR-0110 §6)", async () => {
    const { fake, id } = await policy("working");
    const [trust] = await heldTrusts(fake, id);

    expect(screen.getByRole("heading", { name: "mycroblog/infra · branch main" })).not.toBeNull();
    const about = words(section("About this trust policy"));
    for (const fact of [
      "https://token.actions.githubusercontent.com",
      "repo:mycroblog/infra:ref:refs/heads/main",
      "repo:mycroblog@2038417/infra@918273645:ref:refs/heads/main",
      "repository_id is 918273645",
      "write:statuses",
      momentOf(trust?.created_at ?? ""),
      momentOf(trust?.last_issued_at ?? ""),
    ])
      expect(about).toContain(fact);
    expect(settingsFindings(document.body)).toEqual([]);
  });

  test("of a condition with several values, says each", async () => {
    await policy("unused");

    expect(words(section("About this trust policy"))).toContain("kubernetes_cluster is blue or green");
    expect(words(section("Latest attempts"))).toContain("No attempts in the last 14 days.");
    expect(refused()).toEqual([]);
  });

  test("tells a stranger's job, which got no token, from the reader's, and does not call the policy refused for it", async () => {
    await policy("working");

    expect(refused()).toEqual([]);
    const [stranger = "", issued = ""] = attempts();
    expect(stranger).toContain("repo:someone-else/fork-of-the-infrastructure:ref:refs/heads/main");
    expect(stranger).toContain("Another sub");
    expect(stranger).not.toContain("Refused");
    expect(issued).toContain("Token issued");
  });

  test("whose job asks for another audience, says at the top how to fix it, and Copy audience copies this server's origin", async () => {
    const { user, fake, id } = await policy("failing");
    const [trust] = await heldTrusts(fake, id);
    const latest = momentOf(trust?.attempts[0]?.attempted_at ?? "");

    expect(refused()).toEqual([`Refused ${latest}`]);
    const top = section(`Refused ${latest}`);
    expect(words(top)).toContain(`Request an ID token whose only audience is ${fakeOrigin}, with no slash at the end.`);
    await user.click(within(top).getByRole("button", { name: "Copy audience" }));

    await waitFor(() => {
      if (said().length === 0) throw new Error("test: the screen says nothing yet");
    });
    expect(said()).toEqual(["Copied"]);
    expect(await clipboard().readText()).toBe(fakeOrigin);
  });

  test("whose job has another sub and never got a token, says so at the top with that sub, which Copy sub copies whole", async () => {
    const { user } = await policy("mistaken");
    const sub = "repo:mycroblog/website:environment:github-pages";

    const [top = ""] = refused();
    expect(words(section(top))).toContain(sub);
    await user.click(within(section(top)).getByRole("button", { name: "Copy sub" }));

    await waitFor(() => {
      if (said().length === 0) throw new Error("test: the screen says nothing yet");
    });
    expect(await clipboard().readText()).toBe(sub);
  });

  test("does not let a stranger's job hide the reader's own refusal before it", async () => {
    await policy(
      "working",
      withAttempts([
        { outcome: "subject", subject: "repo:someone-else/fork:ref:refs/heads/main" },
        { outcome: "audience" },
        { outcome: "issued" },
      ]),
    );

    expect(refused()).toHaveLength(1);
    expect(words(section(refused()[0] ?? ""))).toContain("audience");
  });

  // Each refusal the server names, by what its fix is about.
  for (const [outcome, says] of [
    ["type", /\bnot an ID token\b.*\bSend the ID token\b/],
    ["lifetime", /\bexp\b.*\b24 hours\b/],
    ["claim", /\brepository_id\b/],
    ["scope", /\bAsk only for scopes this trust policy gives: write:statuses/],
  ] as const)
    test(`says how to fix a job refused for its ${outcome}`, async () => {
      await policy(
        "working",
        withAttempts([{ outcome, ...(outcome === "claim" ? { claim: "repository_id" } : {}) }, { outcome: "issued" }]),
      );

      expect(words(section(refused()[0] ?? ""))).toMatch(says);
    });

  test("says that a job was refused, with no reason and no fix, for an outcome this client does not know, which a newer server may send", async () => {
    await policy(
      "working",
      // No version of the specification this client was built from has it.
      withAttempts([{ outcome: "revoked" as OAuthAppTrustAttempt["outcome"] }, { outcome: "issued" }]),
    );

    expect(attempts()[0]).toMatch(/^repo:mycroblog\/infra:ref:refs\/heads\/main Refused \w+ \d/);
    expect(attempts()[1]).toContain("Token issued");
    expect(refused()).toEqual([]);
    expect(words(screen.getByRole("main"))).not.toContain("revoked");
  });

  test("of an address that names no policy of the app, says so and leads to the app", async () => {
    const { id } = await policy("missing");

    const missing = screen.getByRole("alert");
    expect(words(missing)).toContain("This trust policy is not among the trust policies of the app.");
    expect(within(missing).getByRole("link", { name: "Morning bot" }).getAttribute("href")).toBe(
      `/settings/apps/${id}`,
    );
    expect(sections()).toEqual([]);
  });
});

describe("deleting a policy", () => {
  const remove = () => offered("Delete trust policy", "Delete this trust policy for good", "Delete");
  const asking = () => screen.findByRole("alertdialog", { name: "Delete this trust policy?" });

  test("asks first, saying what stops working, then deletes it, reads the list again and goes back to the app", async () => {
    const { user, fake, id, trustId, address, requests } = await policy("working");
    await user.click(remove());
    const dialog = await asking();
    expect(words(dialog)).toContain(
      "Every token it gave stops working at once, and jobs get no new tokens with it. This cannot be undone.",
    );
    expect(buttonsOf(dialog)).toEqual(["Close", "Cancel", "Delete"]);
    expect(await heldTrusts(fake, id)).toHaveLength(1);
    const before = requests.length;

    await user.click(within(dialog).getByRole("button", { name: "Delete" }));

    await waitFor(() => {
      if (address.backs === 0) throw new Error("test: the screen did not go back yet");
    });
    expect(address.backs).toBe(1);
    expect(await heldTrusts(fake, id)).toEqual([]);
    await waitFor(() => {
      if (requests.length < before + 2) throw new Error("test: the list was not read again yet");
    });
    expect(requests.slice(before)).toEqual([
      `DELETE /oauth_apps/${id}/trusts/${trustId}`,
      `GET /oauth_apps/${id}/trusts`,
    ]);
    // On its way out, the screen does not say that the policy it deleted is missing.
    expect(alerts()).toEqual([]);
  });

  test("Cancel deletes nothing", async () => {
    const { user, fake, id, address } = await policy("working");
    await user.click(remove());

    await user.click(within(await asking()).getByRole("button", { name: "Cancel" }));

    await closed();
    expect(await heldTrusts(fake, id)).toHaveLength(1);
    expect(address.backs).toBe(0);
  });

  test("of one that is gone already goes back, as one the server deleted", async () => {
    const { user, fake, id, trustId, address } = await policy("working");
    await user.click(remove());
    const dialog = await asking();
    await removedElsewhere(fake, `/oauth_apps/${id}/trusts/${trustId}`);

    await user.click(within(dialog).getByRole("button", { name: "Delete" }));

    await waitFor(() => {
      if (address.backs === 0) throw new Error("test: the screen did not go back yet");
    });
    expect(alerts()).toEqual([]);
  });

  test("that the server refuses stays in the confirmation, in the server's words", async () => {
    const { user, fake, address } = await policy("working");
    fake.script("DELETE /oauth_apps/{id}/trusts/{trust_id}", {
      fail: { type: "about:blank", title: "The server could not delete it", status: 500 },
    });
    await user.click(remove());

    await user.click(within(await asking()).getByRole("button", { name: "Delete" }));

    expect(words(await within(await asking()).findByRole("alert"))).toBe("The server could not delete it");
    expect(address.backs).toBe(0);
  });
});
