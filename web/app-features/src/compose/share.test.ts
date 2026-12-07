// SPDX-License-Identifier: AGPL-3.0-only

// What the share page (#3902) reads of its query: the body built from `title`, `text` and `url`, a visibility of the
// server's, and the post it replies to or quotes, by ID or by address, under the names the issue accepted; any other
// name or value is ignored.

import { describe, expect, test } from "bun:test";
import { parseShare, sharedText } from "./share";

describe("sharedText", () => {
  test("the title, then the text, then the URL, each on a line of its own", () => {
    expect(sharedText("Bread at dawn", "Worth the wait.", "https://bakery.example/a")).toBe(
      "Bread at dawn\nWorth the wait.\nhttps://bakery.example/a",
    );
  });

  test("each part trimmed, and an empty or blank one left out with no blank line in its place", () => {
    expect(sharedText("  Bread at dawn \n", "", " https://bakery.example/a ")).toBe(
      "Bread at dawn\nhttps://bakery.example/a",
    );
    expect(sharedText(undefined, "  \n ", "https://bakery.example/a")).toBe("https://bakery.example/a");
    expect(sharedText(" ", " Worth the wait. ", undefined)).toBe("Worth the wait.");
    expect(sharedText(undefined, undefined, undefined)).toBe("");
  });

  test("the title is left out when the text already starts with it", () => {
    expect(sharedText("Bread at dawn", "Bread at dawn: worth the wait.", "https://bakery.example/a")).toBe(
      "Bread at dawn: worth the wait.\nhttps://bakery.example/a",
    );
    expect(sharedText(" Bread at dawn ", "  Bread at dawn, again", undefined)).toBe("Bread at dawn, again");
  });

  test("the title stays when the text holds it elsewhere than at its start", () => {
    expect(sharedText("Bread", "Fresh Bread", undefined)).toBe("Bread\nFresh Bread");
  });
});

describe("parseShare", () => {
  test("the body is built from title, text and url", () => {
    expect(parseShare({ title: "Bread at dawn", text: "Worth the wait.", url: "https://bakery.example/a" }).text).toBe(
      "Bread at dawn\nWorth the wait.\nhttps://bakery.example/a",
    );
  });

  test("nothing given is an empty post that answers no post, with no visibility", () => {
    const shared = parseShare({});
    expect(shared.text).toBe("");
    expect(shared.visibility).toBeUndefined();
    expect(shared.to).toBeUndefined();
  });

  for (const visibility of ["public", "local", "unlisted", "private", "direct"] as const)
    test(`visibility ${visibility} is applied`, () => {
      expect(parseShare({ text: "hi", visibility }).visibility).toBe(visibility);
    });

  // Misskey's own values, a case of a known one, and none at all.
  for (const visibility of ["home", "followers", "specified", "Public", "", "everyone"])
    test(`visibility "${visibility}" is ignored`, () => {
      const shared = parseShare({ text: "hi", visibility });
      expect(shared.visibility).toBeUndefined();
      expect(shared.text).toBe("hi");
    });

  test("a reply or a quote by ID or by address, under each name that means it", () => {
    const uri = "https://far.example/notes/1";
    expect(parseShare({ replyId: "42" }).to).toEqual({ kind: "reply", by: "id", value: "42" });
    expect(parseShare({ replyUri: uri }).to).toEqual({ kind: "reply", by: "uri", value: uri });
    expect(parseShare({ quoteId: "42" }).to).toEqual({ kind: "quote", by: "id", value: "42" });
    expect(parseShare({ quoteUri: uri }).to).toEqual({ kind: "quote", by: "uri", value: uri });
    expect(parseShare({ renoteId: "42" }).to).toEqual({ kind: "quote", by: "id", value: "42" });
    expect(parseShare({ renoteUri: uri }).to).toEqual({ kind: "quote", by: "uri", value: uri });
  });

  test("a reply wins over a quote; an ID over an address; quoteId, quoteUri, renoteId, renoteUri in that order", () => {
    const all = {
      replyId: "r1",
      replyUri: "https://far.example/r",
      quoteId: "q1",
      quoteUri: "https://far.example/q",
      renoteId: "n1",
      renoteUri: "https://far.example/n",
    };
    expect(parseShare(all).to).toEqual({ kind: "reply", by: "id", value: "r1" });
    const { replyId: _r, ...noReplyId } = all;
    expect(parseShare(noReplyId).to).toEqual({ kind: "reply", by: "uri", value: "https://far.example/r" });
    const { replyUri: _u, ...quotes } = noReplyId;
    expect(parseShare(quotes).to).toEqual({ kind: "quote", by: "id", value: "q1" });
    const { quoteId: _q, ...noQuoteId } = quotes;
    expect(parseShare(noQuoteId).to).toEqual({ kind: "quote", by: "uri", value: "https://far.example/q" });
    const { quoteUri: _qu, ...renotes } = noQuoteId;
    expect(parseShare(renotes).to).toEqual({ kind: "quote", by: "id", value: "n1" });
    const { renoteId: _n, ...renoteUri } = renotes;
    expect(parseShare(renoteUri).to).toEqual({ kind: "quote", by: "uri", value: "https://far.example/n" });
  });

  test("a value that is not a string is ignored, as if the name were not given", () => {
    const shared = parseShare({
      title: 7,
      text: ["Worth", "the wait."],
      url: { href: "https://bakery.example/a" },
      visibility: ["public"],
      replyId: 42,
      quoteUri: null,
    });
    expect(shared.text).toBe("");
    expect(shared.visibility).toBeUndefined();
    expect(shared.to).toBeUndefined();
    expect(parseShare({ replyId: 42, quoteId: "q1" }).to).toEqual({ kind: "quote", by: "id", value: "q1" });
  });

  test("the names the issue did not accept are ignored", () => {
    const shared = parseShare({
      text: "Worth the wait.",
      localOnly: "true",
      visibleAccts: "sam@far.example",
      fileIds: "f1",
      channelId: "c1",
      poll: "yes",
      cw: "spoilers",
      in_reply_to_id: "42",
      quote_id: "42",
    });
    expect(shared).toEqual({ text: "Worth the wait." });
  });
});
