// SPDX-License-Identifier: AGPL-3.0-only

// What a post shows of the voice chat room its text links to (ADR-0100 §17): the room's card in place of a link card,
// open with its host, speakers, headcount and a Join to the room's page, or ended with its name alone; and the trailing
// link to the room left out of the text where the card is drawn.

import { describe, expect, test } from "bun:test";
import { cleanup, screen, within } from "@testing-library/react";
import { Post } from "./post";
import { ServerDomain } from "./post-content";
import type { PostStatus, PostVoiceRoom } from "./status";
import { inLocale, ken, status } from "./test/post";

const roomId = "01890a5d-ac96-774b-bcce-b302099a8057";
const url = `https://my.example/voice/${roomId}`;
const sora = { ...ken, id: "sora", username: "sora", acct: "sora", display_name: "Sora", emojis: [] };
const open: PostVoiceRoom = {
  id: roomId,
  state: "open",
  name: "Morning coffee",
  host: ken,
  speakers: [sora],
  participants_count: 14,
};
const ended: PostVoiceRoom = { id: roomId, state: "ended", name: "Morning coffee" };
const ending = `<p>Come and talk</p><p><a href="${url}">${url}</a></p>`;
const midText = `<p>Join us at <a href="${url}">${url}</a> now</p>`;
const card = {
  url: "https://blog.example/posts/rye",
  title: "Rye bread",
  description: "",
  site_name: "blog.example",
  link_url: "https://blog.example/posts/rye",
};

/** The post of `over` read on my.example by a reader of `locale`, alone in the document. */
function post(over: Partial<PostStatus>, locale = "en") {
  cleanup();
  inLocale(
    <ServerDomain value="my.example">
      <Post status={status(over)} onAction={() => undefined} />
    </ServerDomain>,
    locale,
  );
  const [article] = screen.getAllByRole("article");
  if (article === undefined) throw new Error("test: the post drew no article");
  return within(article);
}

const roomLink = (part: ReturnType<typeof post>) => part.queryByRole("link", { name: /my\.example\/voice/ });

describe("an open room's card", () => {
  test("names the room, says it is open, its host, its speakers and headcount, and joins on the room's page", () => {
    const part = post({ content: ending, voice_room: open });

    expect(part.getByText("Open now")).not.toBeNull();
    expect(part.getAllByText("Morning coffee").length).toBeGreaterThan(0);
    expect(part.getByText(/Hosted by\s*Kenji/)).not.toBeNull();
    expect(part.getByText("speaking")).not.toBeNull();
    expect(part.getAllByText(/14/).length).toBeGreaterThan(0);
    const join = part.getByRole("link", { name: /^Join\b.*Morning coffee/ });
    expect(join.getAttribute("href")).toBe(`/voice/${roomId}`);
  });

  test("leaves the trailing link to the room out of the text, and keeps the words before it", () => {
    const part = post({ content: ending, voice_room: open });

    expect(roomLink(part)).toBeNull();
    expect(part.getByText("Come and talk")).not.toBeNull();
  });

  test("keeps a link to the room in the middle of the text", () => {
    const part = post({ content: midText, voice_room: open });

    expect(roomLink(part)?.getAttribute("href")).toBe(url);
    expect(part.getByRole("link", { name: /^Join\b/ })).not.toBeNull();
  });

  test("is drawn in place of a link card", () => {
    const part = post({ content: ending, voice_room: open, card });

    expect(part.queryByText("Rye bread")).toBeNull();
    expect(part.getByRole("link", { name: /^Join\b/ })).not.toBeNull();
  });

  test("is not drawn with media, and the link stays", () => {
    const part = post({
      content: ending,
      voice_room: open,
      media_attachments: [{ id: "m", type: "image", preview_url: "https://m.example/s.webp", description: "Soup" }],
    });

    expect(part.queryByRole("link", { name: /^Join\b/ })).toBeNull();
    expect(roomLink(part)).not.toBeNull();
  });

  test("reads in Japanese", () => {
    const part = post({ content: ending, voice_room: open }, "ja");

    expect(part.getByText("開催中")).not.toBeNull();
    expect(part.getByText(/ホスト:\s*Kenji/)).not.toBeNull();
    expect(part.getByRole("link", { name: /^参加する/ }).getAttribute("href")).toBe(`/voice/${roomId}`);
  });
});

describe("an ended room's card", () => {
  test("says it ended, with the room's name and no Join or link to it", () => {
    const part = post({ content: ending, voice_room: ended });

    expect(part.getByText("Ended")).not.toBeNull();
    expect(part.getByText("Morning coffee")).not.toBeNull();
    expect(part.queryByRole("link", { name: /^Join\b/ })).toBeNull();
    expect(part.queryByText("Open now")).toBeNull();
    expect(part.queryAllByRole("link").some((link) => link.getAttribute("href")?.includes("/voice/"))).toBe(false);
  });
});

describe("a post without a room", () => {
  test("keeps the link to the room as a plain link and shows no card", () => {
    const part = post({ content: ending });

    expect(roomLink(part)?.getAttribute("href")).toBe(url);
    expect(part.queryByRole("link", { name: /^Join\b/ })).toBeNull();
    expect(part.queryByText("Open now")).toBeNull();
  });
});
