// SPDX-License-Identifier: AGPL-3.0-only

// The placeholder slot, as assistive technology and the keyboard get it: loading a busy status that says what loads,
// its skeletons hidden; empty and emptied by a filter a status of its sentence, the empty one's action a link or a
// button; failed an alert with the slot's own Try again, busy while it runs and the alert staying. The area's create
// link at its heading's end, named by its label and showing it in a tooltip. How each looks in its place, and the
// delay of the skeletons, are the stories' (Placeholder) and their layout test (web/e2e/catalog/specs/layout/
// placeholder.spec.ts).

import { expect, mock, test } from "bun:test";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { I18nProvider } from "@my/design-system";
import { IconLink } from "./button";
import { Placeholder } from "./placeholder";

test("loading is a busy status that says what loads, its skeletons hidden from assistive technology", () => {
  render(<Placeholder place="column" state="loading" shape="post" label="Loading posts…" />);
  const status = screen.getByRole("status", { busy: true });

  const heard = [...status.children].filter((child) => child.getAttribute("aria-hidden") !== "true");
  expect(heard.map((child) => child.textContent)).toEqual(["Loading posts…"]);
  expect(status.children.length).toBeGreaterThan(1);
});

test("empty is a status of its sentence, with its action as a link or a button", async () => {
  const user = userEvent.setup();
  const add = mock(() => undefined);
  const { rerender } = render(
    <Placeholder
      place="section"
      state="empty"
      icon="list"
      text="No lists yet."
      action={{ label: "New list", href: "/lists/new" }}
    />,
  );
  const status = screen.getByRole("status");
  expect(status.getAttribute("aria-busy")).toBeNull();
  expect(within(status).getByText("No lists yet.")).not.toBeNull();
  expect(within(status).getByRole("link", { name: "New list" }).getAttribute("href")).toBe("/lists/new");

  rerender(
    <Placeholder
      place="section"
      state="empty"
      icon="list"
      text="No lists yet."
      action={{ label: "New list", onPress: add }}
    />,
  );
  await user.click(screen.getByRole("button", { name: "New list" }));
  expect(add).toHaveBeenCalledTimes(1);

  rerender(<Placeholder place="aside" state="empty" icon="room" text="No room is open now." />);
  expect(within(screen.getByRole("status")).queryAllByRole("button")).toHaveLength(0);
  expect(within(screen.getByRole("status")).queryAllByRole("link")).toHaveLength(0);
});

test("emptied by a filter is a status of its sentence alone", () => {
  render(<Placeholder place="section" state="filtered" text="No events match. Clear the filter to see them all." />);
  const status = screen.getByRole("status");

  expect(status.textContent).toBe("No events match. Clear the filter to see them all.");
  expect(within(status).queryAllByRole("button")).toHaveLength(0);
  expect(within(status).queryAllByRole("link")).toHaveLength(0);
});

test("failed is an alert with the slot's own Try again, busy while it runs, the alert staying", async () => {
  const user = userEvent.setup();
  const retry = mock(() => undefined);
  const { rerender } = render(
    <Placeholder place="column" state="failed" text="The posts could not be loaded." onRetry={retry} />,
  );
  const alert = screen.getByRole("alert");
  expect(within(alert).getByText("The posts could not be loaded.")).not.toBeNull();

  await user.click(within(alert).getByRole("button", { name: "Try again" }));
  expect(retry).toHaveBeenCalledTimes(1);

  rerender(
    <Placeholder place="column" state="failed" text="The posts could not be loaded." onRetry={retry} retrying />,
  );
  const busy = within(screen.getByRole("alert")).getByRole("button", { name: "Try again", busy: true });
  // Busy, it ignores presses, and the slot never says it loads again.
  await user.click(busy);
  expect(retry).toHaveBeenCalledTimes(1);
  expect(screen.queryAllByRole("status", { busy: true })).toHaveLength(0);
});

test("the slot's own Try again is in the reader's language", () => {
  render(
    <I18nProvider locale="ja">
      <Placeholder place="section" state="failed" text="イベントを読み込めませんでした。" onRetry={() => undefined} />
    </I18nProvider>,
  );

  expect(within(screen.getByRole("alert")).getByRole("button", { name: "もう一度試す" })).not.toBeNull();
  expect(screen.queryAllByRole("button", { name: "Try again" })).toHaveLength(0);
});

test("the area's create link is a link named by its label, which a tooltip shows as the keyboard focuses it", async () => {
  const user = userEvent.setup();
  render(
    <>
      <button type="button">Before</button>
      <IconLink href="/events/new" icon="add" label="Create an event" />
    </>,
  );
  const link = screen.getByRole("link", { name: "Create an event" });
  expect(link.getAttribute("href")).toBe("/events/new");
  expect(screen.queryAllByRole("tooltip")).toHaveLength(0);

  await user.tab();
  await user.tab();
  expect(document.activeElement).toBe(link);
  const tip = await screen.findByRole("tooltip");
  expect(tip.textContent).toBe("Create an event");
  // The tooltip repeats the name: no description says it again.
  const described = (link.getAttribute("aria-describedby") ?? "").split(" ").filter((id) => id !== "");
  expect(described.map((id) => document.getElementById(id)?.textContent ?? "")).not.toContain("Create an event");

  await user.tab({ shift: true });
  await waitFor(() => {
    if (screen.queryAllByRole("tooltip").length !== 0) throw new Error("test: the tooltip stays open after the blur");
  });
});
