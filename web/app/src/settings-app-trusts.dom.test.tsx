// SPDX-License-Identifier: AGPL-3.0-only

// The trust policies of an app in the app (#4276, ADR-0090 §20), what its routes decide: the app's screen leads to the
// form of a new policy and to each policy, at addresses of their own under it, titled by what they show, with their way
// back to it; a policy added or deleted there shows on the app's screen once the reader is back; and a login
// provider's confirmation is read once and leaves the address. What each screen shows and does with a press is the
// feature's test (app-features, settings/apps/trust*.dom.test.tsx).

import { beforeEach, describe, expect, test } from "bun:test";
import { confirmationKeptKey } from "@my/app-features";
import { fakeExternalConfirmation } from "@my/e2e/fake";
import { screen, waitFor, within } from "@testing-library/react";
import { main, renderApp, words, type TestApp } from "./test/app";
import { fakeApp } from "./test/server";

const title = "OIDC trust policies";

/** The title of the screen in place, as its heading says it. */
const heading = () =>
  main()
    .queryAllByRole("heading", { level: 1 })
    .map((h) => h.textContent)
    .join();

/** Waits until the screen titled `name` is in place at `path`. */
const at = (app: TestApp, path: string, name: string) =>
  waitFor(() => {
    if (app.path() !== path || heading() !== name)
      throw new Error(`test: the app is at ${app.path()}, on the screen "${heading()}"`);
  });

/** The section of the trust policies with `count` of them, once it is drawn. */
const policies = (count: number) =>
  main().findByRole("region", { name: new RegExp(`^${title}${count === 0 ? "" : `\\s*${String(count)}`}$`) });

const field = (name: string) => main().getByRole<HTMLInputElement>("textbox", { name });

/** Writes `text` in the field labelled `name`, as one paste. */
async function write(app: TestApp, name: string, text: string) {
  await app.user.click(field(name));
  await app.user.paste(text);
}

/** The first app of the reader, whose apps start with the policies `appTrusts`, and its address. */
function served(appTrusts: readonly ("working" | "unused")[]) {
  const on = fakeApp({ access: { appTrusts } });
  const id = on.fake.appId("own", 0);
  return { on, id, own: `/settings/apps/${id}` };
}

beforeEach(() => {
  sessionStorage.clear();
});

describe("a policy added", () => {
  test("from the app's screen, at an address under it, is on the app's screen as the reader comes back to it", async () => {
    const { on, own } = served(["working"]);
    const app = await renderApp(own, { on });
    await app.user.click(within(await policies(1)).getByRole("link", { name: "Add a trust policy" }));
    await at(app, `${own}/trusts/new`, "Add a trust policy");
    expect(app.title()).toContain("Add a trust policy");
    await main().findByRole("textbox", { name: "Owner" });
    await write(app, "Owner", "mycroblog");
    await write(app, "Repository", "docs");
    await write(app, "Branch", "main");

    await app.user.click(main().getByRole("button", { name: "Add a trust policy" }));
    const dialog = await screen.findByRole("dialog", { name: "Confirm it's you" });
    await app.user.type(within(dialog).getByLabelText("Current password"), "demo-password-yuki");
    await app.user.click(within(dialog).getByRole("button", { name: "Confirm" }));

    await at(app, own, "Morning bot");
    const [first = "", second = "", ...others] = within(await policies(2))
      .getAllByRole("listitem")
      .map(words);
    expect(first).toContain("mycroblog/infra · branch main");
    expect(second).toContain("mycroblog/docs · branch main");
    expect(others).toEqual([]);
  });

  test("back from a login provider that confirmed the reader, the form is as they left it, and the confirmation leaves the address", async () => {
    const { on, own } = served([]);
    sessionStorage.setItem(
      confirmationKeptKey("oauth_app_trust"),
      JSON.stringify({ platform: "other", subjects: { other: "system:serviceaccount:news:publisher" } }),
    );
    const app = await renderApp(
      `${own}/trusts/new#external_confirmation=${fakeExternalConfirmation}&operation=oauth_app_trust&provider=${on.fake.loginProviderId("github")}`,
      { on },
    );

    expect((await main().findByRole<HTMLTextAreaElement>("textbox", { name: "Accepted values of sub" })).value).toBe(
      "system:serviceaccount:news:publisher",
    );
    expect(words(screen.getByRole("main"))).toContain("You confirmed it's you with GitHub.");
    expect(app.path()).toBe(`${own}/trusts/new`);
    expect(app.path()).not.toContain(fakeExternalConfirmation);
  });
});

describe("a policy of the app", () => {
  test("opens from its row, at an address under the app's, titled by its name, and its way back leads to the app", async () => {
    const { on, own } = served(["working"]);
    const app = await renderApp(own, { on });

    await app.user.click(within(await policies(1)).getByRole("link", { name: /^mycroblog\/infra/ }));

    await at(app, `${own}/trusts/${on.fake.appTrustId("working")}`, "mycroblog/infra · branch main");
    expect(app.title()).toContain("mycroblog/infra · branch main");
    await app.user.click(main().getByRole("button", { name: "Morning bot" }));
    await at(app, own, "Morning bot");
  });

  test("deleted, leads back to the app's screen, which no longer lists it", async () => {
    const { on, own } = served(["working", "unused"]);
    const app = await renderApp(own, { on });
    await app.user.click(within(await policies(2)).getByRole("link", { name: /^mycroblog\/infra/ }));

    await app.user.click(await main().findByRole("button", { name: "Delete" }));
    const dialog = await screen.findByRole("alertdialog", { name: "Delete this trust policy?" });
    await app.user.click(within(dialog).getByRole("button", { name: "Delete" }));

    await at(app, own, "Morning bot");
    const [left = "", ...others] = within(await policies(1))
      .getAllByRole("listitem")
      .map(words);
    expect(left).toContain("system:serviceaccount:announcements:publisher");
    expect(others).toEqual([]);
    expect(main().queryAllByRole("alert")).toHaveLength(0);
  });
});

for (const place of ["new", "01900000-0000-7000-8000-000000000000"])
  test(`asks a reader without a session to sign in, at the address of the policy ${place}`, async () => {
    await renderApp(`/settings/apps/01900000-0000-7000-8000-000000000000/trusts/${place}`, { visitor: true });

    expect(main().getByRole("status").textContent).toMatch(/^Sign in to see this screen\.\s*Sign in$/);
    expect(main().queryAllByRole("textbox")).toHaveLength(0);
  });
