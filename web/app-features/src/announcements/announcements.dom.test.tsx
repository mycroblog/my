// SPDX-License-Identifier: AGPL-3.0-only

// The announcements as a feature: the list marks the unread ones, an announcement opened is read, and its page is
// set as an article's.

import { expect, test } from "bun:test";
import { fakeData, renderFeature } from "../test/feature";
import { screen, waitFor, within } from "@testing-library/react";
import { AnnouncementList, AnnouncementPage } from "./announcements";
import { loadAnnouncement, loadAnnouncements } from "./load";

test("an announcement is unread in the list until its page is opened, which reads it", async () => {
  const { fake, data } = fakeData({ viewer: "sam" });
  await loadAnnouncements(data);
  const { data: all } = await data.api.GET("/announcements");
  const first = all?.items[0];
  if (first === undefined) throw new Error("test: the server has no announcement");
  const unread = () =>
    within(screen.getByRole("article", { name: first.title })).queryAllByRole("img", { name: "Unread" });
  const read = fake.script("POST /announcements/{id}/read", { hold: "request" });
  await loadAnnouncement(data, first.id);
  renderFeature(
    data,
    <>
      <AnnouncementList />
      <AnnouncementPage id={first.id} onBack={() => undefined} />
    </>,
  );

  await read.arrived();
  expect(unread()).toHaveLength(1);
  read.release();
  await waitFor(() => {
    if (unread().length !== 0) throw new Error("the list still says the announcement is unread");
  });
});

test("an announcement's page sets the headings and the tables of its text as an article's, under its title", async () => {
  const { fake, data } = fakeData({ viewer: "sam" });
  const { data: all } = await data.api.GET("/announcements");
  const first = all?.items[0];
  if (first === undefined) throw new Error("test: the server has no announcement");
  fake.script("GET /announcements/{id}", {
    change: (a) => ({
      ...a,
      content:
        "<h3>What changes</h3><table><thead><tr><th>From</th></tr></thead><tbody><tr><td>3:00</td></tr></tbody></table>",
    }),
  });
  await loadAnnouncement(data, first.id);
  renderFeature(data, <AnnouncementPage id={first.id} onBack={() => undefined} />);

  const title = await screen.findByRole("heading", { level: 2, name: first.title });
  const inside = screen.getByRole("heading", { level: 3, name: "What changes" });
  expect(title.compareDocumentPosition(inside) & Node.DOCUMENT_POSITION_FOLLOWING).not.toBe(0);
  expect(within(screen.getByRole("table")).getByRole("columnheader", { name: "From" })).toBeDefined();
});
