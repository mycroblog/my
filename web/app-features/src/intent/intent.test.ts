// SPDX-License-Identifier: AGPL-3.0-only

// What the intents page (#3917) reads of its query, as FEP-3b86's templates fill it: `follow` names an account, as an
// `acct:` URI, a handle or the address of a profile, which the lookup takes; `reply` names the post replied to.

import { describe, expect, test } from "bun:test";
import { followOf, parseIntent } from "./intent";

describe("followOf", () => {
  for (const [object, acct] of [
    ["acct:sam@far.example", "sam@far.example"],
    ["ACCT:sam@far.example", "sam@far.example"],
    ["Acct:sam@far.example", "sam@far.example"],
    ["@sam@far.example", "sam@far.example"],
    ["sam@far.example", "sam@far.example"],
    ["https://far.example/@sam", "https://far.example/@sam"],
    ["http://far.example/users/sam", "http://far.example/users/sam"],
  ] as const)
    test(`"${object}" is looked up as ${acct}`, () => {
      expect(followOf(object)).toBe(acct);
    });

  for (const object of ["sam", "@sam", "acct:sam", "sam@localhost", "acct:sam@localhost", "", "ftp://far.example/@sam"])
    test(`"${object}" names no account`, () => {
      expect(followOf(object)).toBeUndefined();
    });
});

describe("parseIntent", () => {
  test("follow names the account to follow", () => {
    expect(parseIntent({ follow: "acct:sam@far.example" })).toEqual({ kind: "follow", acct: "sam@far.example" });
    expect(parseIntent({ follow: "https://far.example/@sam" })).toEqual({
      kind: "follow",
      acct: "https://far.example/@sam",
    });
  });

  test("reply names the post replied to, as it was given", () => {
    expect(parseIntent({ reply: "https://far.example/notes/1" })).toEqual({
      kind: "reply",
      uri: "https://far.example/notes/1",
    });
  });

  test("a follow wins over a reply", () => {
    expect(parseIntent({ follow: "@sam@far.example", reply: "https://far.example/notes/1" })).toEqual({
      kind: "follow",
      acct: "sam@far.example",
    });
  });

  test("a follow that names no account falls back to the reply", () => {
    expect(parseIntent({ follow: "sam", reply: "https://far.example/notes/1" })).toEqual({
      kind: "reply",
      uri: "https://far.example/notes/1",
    });
  });

  test("nothing it can act on is no intent", () => {
    expect(parseIntent({})).toBeUndefined();
    expect(parseIntent({ follow: "sam" })).toBeUndefined();
    expect(parseIntent({ object: "acct:sam@far.example", inReplyTo: "https://far.example/notes/1" })).toBeUndefined();
  });

  test("a value that is not a string is ignored", () => {
    expect(parseIntent({ follow: 42, reply: ["https://far.example/notes/1"] })).toBeUndefined();
    expect(parseIntent({ follow: ["acct:sam@far.example"], reply: "https://far.example/notes/1" })).toEqual({
      kind: "reply",
      uri: "https://far.example/notes/1",
    });
  });
});
