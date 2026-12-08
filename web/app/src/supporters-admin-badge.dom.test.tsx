// SPDX-License-Identifier: AGPL-3.0-only

// The badge of a supporter plan's role in the administration (#3940, ADR-0070 §10, ADR-0072 §5), on the fake API, as
// what follows a press: a plan's facts say its badge, or None; its form holds the badge's label and, while there is
// one, its color with a sample; a label changed, a color changed and a badge emptied are sent as the change, removal
// or nothing the server takes; a label too long is refused before anything is sent; the server's refusals of the
// label and of the color stand under their field, which takes the focus; and a new plan's role with a badge fills the
// badge in, unless the reader wrote one first. What each screen shows at rest is the stories' (PlanBadge, Plan).

import { expect, test } from "bun:test";
import type { components } from "@mycroblog/mykit";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { main, renderApp, words, type TestApp } from "./test/app";
import { fakeApp } from "./test/server";

/** The fake of the administrator hana, with the supporter program of its stories. */
const server = () => fakeApp({ viewer: "hana", supportersAdmin: {} });

/** Waits until the app has no read on its way. */
const settled = (app: TestApp) =>
  waitFor(() => {
    if (app.data.queryClient.isFetching() > 0) throw new Error("test: the screen's reads are on their way");
  });

/** Renders the app on `on` at `at`, and returns once the screen's reads are in. */
async function open(on: ReturnType<typeof server>, at: string) {
  const app = await renderApp(at, { on });
  await main().findByRole("heading", { level: 1 });
  await settled(app);
  return app;
}

/** The plan of `key`'s screen. */
async function plan(key: string) {
  const on = server();
  const app = await open(on, `/admin/supporters/plans/${on.fake.supportersAdmin.planId(key)}`);
  return Object.assign(app, { on });
}

// The badge's fields stand in a group named Badge, as the role's permissions stand in one named Permissions.
const group = (name: string) => within(main().getByRole("group", { name }));
const label = () => group("Badge").getByRole<HTMLInputElement>("textbox", { name: "Label" });
const color = () => group("Badge").queryByRole<HTMLSelectElement>("combobox", { name: "Color" });
const button = (name: string) => main().getByRole("button", { name });

/** The words of what describes `field` (`aria-describedby`): its hint, and what is refused of it. */
const description = (field: HTMLElement) =>
  (field.getAttribute("aria-describedby") ?? "")
    .split(" ")
    .map((id) => document.getElementById(id))
    .map((part) => (part === null ? "" : words(part)))
    .join(" ");

/** What the plan's facts say of `term`. */
const fact = (term: string) => {
  const found = main()
    .getAllByRole("term")
    .find((t) => words(t) === term);
  const value = found?.nextElementSibling;
  if (value === null || value === undefined) throw new Error(`test: no fact ${term}`);
  return words(value);
};

/** Replaces what `field` holds with `value`, as a reader types it. */
async function typeIn(app: TestApp, field: HTMLElement, value: string) {
  await app.user.clear(field);
  if (value !== "") await app.user.type(field, value);
}

const labelRule = "Write the badge's label on one line, in 32 characters or fewer.";
const colorRefused = "Choose the badge's color from the list.";

/** The badge of the role of `key` as the server holds it now, asked past the screen. */
async function roleBadge(app: TestApp, key: string) {
  const { data } = await app.data.api.GET("/admin/roles");
  return data?.items.find((r) => r.key === key)?.badge;
}

// The facts.

test("a plan whose role has a badge says it among its facts, after the role", async () => {
  await plan("supporter");
  const terms = main()
    .getAllByRole("term")
    .map((t) => words(t));
  expect(terms.indexOf("Badge")).toBe(terms.indexOf("Role") + 1);
  expect(fact("Badge")).toBe("Supporter");
});

test("a plan whose role has no badge says None", async () => {
  await plan("patron");
  expect(fact("Badge")).toBe("None");
});

// The form.

test("the form holds the badge's label, its color and a sample; the label is one of 32 characters at most", async () => {
  await plan("supporter");
  expect(label().value).toBe("Supporter");
  expect(label().getAttribute("name")).toBe("badge_label");
  expect(label().getAttribute("maxlength")).toBe("32");
  const hint = document.getElementById(label().getAttribute("aria-describedby")?.split(" ")[0] ?? "");
  expect(hint === null ? "" : words(hint)).toBe(
    "Up to 32 characters on one line; empty for none. A member shows it on their profile once they turn it on.",
  );
  expect(color()?.value).toBe("yellow");
});

test("the sample shows the label as it is written", async () => {
  const app = await plan("supporter");
  const before = words(screen.getByRole("main"));
  expect(before).not.toContain("Night owl");
  await typeIn(app, label(), "Night owl");
  // A field's value is no text of the page: the words come from the sample beside the color.
  await waitFor(() => {
    expect(words(screen.getByRole("main"))).toContain("Night owl");
  });
});

test("the color is offered only while the label holds something", async () => {
  const app = await plan("patron");
  expect(label().value).toBe("");
  expect(color()).toBeNull();
  await app.user.type(label(), "Patron");
  await waitFor(() => {
    expect(color()).not.toBeNull();
  });
  await typeIn(app, label(), "");
  await waitFor(() => {
    expect(color()).toBeNull();
  });
});

test("a label changed is sent as the role's new badge, and the facts say it", async () => {
  const app = await plan("supporter");
  const changed = app.on.fake.script("PATCH /admin/supporter_plans/{id}");
  await typeIn(app, label(), "Gold supporter");
  await app.user.click(button("Save"));

  const body = (await changed.arrived()).body;
  expect(body.role_badge).toEqual({ label: "Gold supporter", color: "yellow" });
  expect(body.remove_role_badge).toBeUndefined();
  await waitFor(() => {
    expect(fact("Badge")).toBe("Gold supporter");
  });
  expect(await roleBadge(app, "supporter")).toEqual({ label: "Gold supporter", color: "yellow" });
});

test("a color changed is sent with the label as the role's new badge", async () => {
  const app = await plan("supporter");
  const changed = app.on.fake.script("PATCH /admin/supporter_plans/{id}");
  const select = color();
  if (select === null) throw new Error("test: no color offered");
  await app.user.selectOptions(select, "teal");
  await app.user.click(button("Save"));

  const body = (await changed.arrived()).body;
  expect(body.role_badge).toEqual({ label: "Supporter", color: "teal" });
  expect(body.remove_role_badge).toBeUndefined();
});

test("a badge given to a plan without one is sent with the color chosen", async () => {
  const app = await plan("patron");
  const changed = app.on.fake.script("PATCH /admin/supporter_plans/{id}");
  await app.user.type(label(), "Patron");
  const select = await waitFor(() => {
    const found = color();
    if (found === null) throw new Error("test: no color offered");
    return found;
  });
  await app.user.selectOptions(select, "purple");
  await app.user.click(button("Save"));

  expect((await changed.arrived()).body.role_badge).toEqual({ label: "Patron", color: "purple" });
  await waitFor(() => {
    expect(fact("Badge")).toBe("Patron");
  });
});

test("a label emptied removes the role's badge, and the facts say None", async () => {
  const app = await plan("supporter");
  const changed = app.on.fake.script("PATCH /admin/supporter_plans/{id}");
  await typeIn(app, label(), "");
  await app.user.click(button("Save"));

  const body = (await changed.arrived()).body;
  expect(body.remove_role_badge).toBe(true);
  expect(body.role_badge).toBeUndefined();
  await waitFor(() => {
    expect(fact("Badge")).toBe("None");
  });
  expect(await roleBadge(app, "supporter")).toBeUndefined();
});

test("a change that leaves the badge as it was sends nothing of it", async () => {
  const app = await plan("supporter");
  const changed = app.on.fake.script("PATCH /admin/supporter_plans/{id}");
  await typeIn(app, main().getByRole("textbox", { name: "Monthly price" }), "600");
  await app.user.click(button("Save"));

  const body = (await changed.arrived()).body;
  expect(body.role_badge).toBeUndefined();
  expect(body.remove_role_badge).toBeUndefined();
});

test("a label past 32 characters is refused under it before anything is sent", async () => {
  const app = await plan("supporter");
  const changed = app.on.fake.script("PATCH /admin/supporter_plans/{id}");
  // The field takes no more than 32 characters typed; a value set past it, as an autofill may, is what is checked.
  fireEvent.change(label(), { target: { value: "x".repeat(33) } });
  await app.user.click(button("Save"));

  await waitFor(() => {
    expect(label().getAttribute("aria-invalid")).toBe("true");
  });
  expect(description(label())).toContain(labelRule);
  expect(changed.seen).toHaveLength(0);
});

/** The server's refusal of a plan for `reason`. */
const refusal = (reason: "badge_label" | "badge_color"): components["schemas"]["SupporterPlanProblem"] => ({
  type: "/api/v1/problems/invalid-supporter-plan",
  title: "Unprocessable Content",
  status: 422,
  detail: "The badge breaks a rule.",
  reason,
});

test("the server's refusal of the label stands under the label, which takes the focus", async () => {
  const app = await plan("supporter");
  const changed = app.on.fake.script("PATCH /admin/supporter_plans/{id}", { fail: refusal("badge_label") });
  await typeIn(app, label(), "Gold supporter");
  await app.user.click(button("Save"));
  await changed.arrived();

  await waitFor(() => {
    expect(label().getAttribute("aria-invalid")).toBe("true");
  });
  expect(description(label())).toContain(labelRule);
  await waitFor(() => {
    expect(app.focused()).toBe(label());
  });
});

test("the server's refusal of the color stands under the color, which takes the focus", async () => {
  const app = await plan("supporter");
  const changed = app.on.fake.script("PATCH /admin/supporter_plans/{id}", { fail: refusal("badge_color") });
  const select = color();
  if (select === null) throw new Error("test: no color offered");
  await app.user.selectOptions(select, "teal");
  await app.user.click(button("Save"));
  await changed.arrived();

  await waitFor(() => {
    expect(words(screen.getByRole("main"))).toContain(colorRefused);
  });
  await waitFor(() => {
    expect(app.focused()).toBe(color());
  });
  const refused = color();
  if (refused === null) throw new Error("test: the color is gone");
  expect(description(refused)).toContain(colorRefused);
});

test("a plan's form holds its role's permissions and its badge each as a group named by its label", async () => {
  await plan("supporter");

  expect(group("Permissions").getAllByRole("checkbox").length).toBeGreaterThan(0);
  expect(group("Badge").getByRole("textbox", { name: "Label" })).toBeDefined();
});

// A new plan.

/** The new plan's form with its terms written, its role not chosen yet. */
async function newPlan() {
  const on = server();
  const app = await open(on, "/admin/supporters/plans/new");
  await typeIn(app, main().getByRole("textbox", { name: "Name" }), "Listener");
  await typeIn(app, main().getByRole("textbox", { name: "Monthly price" }), "800");
  await typeIn(app, main().getByRole("textbox", { name: "Order" }), "7");
  return Object.assign(app, { on });
}

test("a new plan's form holds its badge as a group named by its label", async () => {
  await newPlan();

  expect(group("Badge").getByRole("textbox", { name: "Label" })).toBeDefined();
});

test("a new plan on a role with a badge takes the role's badge into the form, and creates the plan with it", async () => {
  const app = await newPlan();
  const created = app.on.fake.script("POST /admin/supporter_plans");
  await app.user.selectOptions(main().getByRole("combobox", { name: "Role" }), "listeners");

  await waitFor(() => {
    expect(label().value).toBe("Listener");
  });
  expect(color()?.value).toBe("teal");
  await app.user.click(button("Create the plan"));

  expect((await created.arrived()).body.role_badge).toEqual({ label: "Listener", color: "teal" });
  await main().findByRole("heading", { level: 2, name: "Listener" });
  await waitFor(() => {
    expect(fact("Badge")).toBe("Listener");
  });
});

test("a new plan keeps the badge the reader wrote before choosing a role with one", async () => {
  const app = await newPlan();
  const created = app.on.fake.script("POST /admin/supporter_plans");
  await app.user.type(label(), "  Night owl  ");
  await app.user.selectOptions(main().getByRole("combobox", { name: "Role" }), "listeners");
  await settled(app);

  expect(label().value).toBe("  Night owl  ");
  await app.user.click(button("Create the plan"));

  const body = (await created.arrived()).body;
  expect(body.role_badge?.label).toBe("Night owl");
});

test("a new plan whose badge is left empty is created with none", async () => {
  const app = await newPlan();
  const created = app.on.fake.script("POST /admin/supporter_plans");
  await app.user.selectOptions(main().getByRole("combobox", { name: "Role" }), "listeners");
  await waitFor(() => {
    expect(label().value).toBe("Listener");
  });
  await typeIn(app, label(), "");
  await app.user.click(button("Create the plan"));

  expect((await created.arrived()).body.role_badge).toBeUndefined();
});
