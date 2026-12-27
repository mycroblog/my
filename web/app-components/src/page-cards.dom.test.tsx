// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, test } from "bun:test";
import { NavigationProvider } from "@my/design-system";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { PostAccountCard, PostEventCard, PostStatusCard, type PostEvent, type PostLinkedStatus } from "./page-cards";
import type { PostAccount } from "./status";

const mika: PostAccount = {
  id: "1",
  username: "mika",
  acct: "mika",
  domain: "my.example",
  display_name: "Mika",
  emojis: [],
};

const event: PostEvent = {
  id: "7",
  title: "Winter meetup",
  starts_at: "2026-11-21T03:00:00Z",
  ends_at: "2026-11-21T05:00:00Z",
  time_zone: "UTC",
  state: "scheduled",
  organizer: mika,
};

const post: PostLinkedStatus = { id: "9", account: mika, excerpt: "Good morning, harbour.", sensitive: false };

const before = Date.parse("2026-11-20T00:00:00Z");

describe("the cards of this server's pages", () => {
  test("an event is one link to its page, named by its title and its organizer, and opens in the app", () => {
    render(<PostEventCard event={event} now={before} kind="Event" />);

    const link = screen.getByRole("link", { name: /^Event Winter meetup .* by Mika$/ });
    expect(link.getAttribute("href")).toBe("/events/7");
    expect(link.getAttribute("target")).toBeNull();
    expect(screen.getAllByRole("link")).toHaveLength(1);
  });

  test("an event says that it was cancelled, or that it ended", () => {
    const { rerender } = render(<PostEventCard event={{ ...event, state: "canceled" }} now={before} kind="Event" />);
    expect(screen.getByText("Cancelled")).not.toBeNull();

    rerender(<PostEventCard event={event} now={Date.parse("2026-11-22T00:00:00Z")} kind="Event" />);
    expect(screen.getByText("Ended")).not.toBeNull();
  });

  test("a post says once that media are kept back: by its content warning, else in words", () => {
    const { rerender } = render(<PostStatusCard status={{ ...post, sensitive: true }} kind="Post" withheld="Kept" />);
    expect(screen.getByRole("link", { name: "Post Good morning, harbour. Kept by Mika" }).getAttribute("href")).toBe(
      "/@mika/status/9",
    );

    rerender(
      <PostStatusCard
        status={{ ...post, excerpt: "", content_warning: "The finale", sensitive: true }}
        kind="Post"
        withheld="Kept"
      />,
    );
    expect(screen.getByRole("link", { name: "Post The finale by Mika" })).not.toBeNull();
  });

  test("a press on a covered picture shows it and does not open the page; a press on the text opens it", async () => {
    const opened: string[] = [];
    const image = { url: "https://my.example/proxy/a.webp", width: 1200, height: 600, blurhash: "IuPrad~U8_" };
    render(
      <NavigationProvider navigate={(to) => opened.push(to)}>
        <PostStatusCard status={{ ...post, image }} kind="Post" withheld="Kept" sensitive />
      </NavigationProvider>,
    );
    const figure = screen.getByRole("link").firstElementChild;
    if (figure === null) throw new Error("no picture");
    expect(document.querySelector("img")).toBeNull();

    await userEvent.click(figure);
    expect(document.querySelector("img")?.getAttribute("src")).toBe(image.url);
    expect(opened).toEqual([]);

    await userEvent.click(screen.getByText("Good morning, harbour."));
    expect(opened).toEqual(["/@mika/status/9"]);
  });

  test("a profile shows its bio as plain text, and nothing for none", () => {
    const { rerender } = render(
      <PostAccountCard account={{ ...mika, note: "<p>Tea &amp; books</p>" }} kind="Profile" />,
    );
    expect(screen.getByRole("link", { name: "Profile Mika @mika@my.example Tea & books" }).getAttribute("href")).toBe(
      "/@mika",
    );

    rerender(<PostAccountCard account={{ ...mika, note: "" }} kind="Profile" />);
    expect(screen.getByRole("link", { name: "Profile Mika @mika@my.example" })).not.toBeNull();
  });
});
