// SPDX-License-Identifier: AGPL-3.0-only

// The handle an account goes by (#3174, #4370): an account of this server by its username alone, one of another
// server with its server, so that two accounts of one name on two servers read differently. The sentences that take it
// are held where a reader sees them: post.dom.test.tsx (a reply's line) and, in @my/app-features,
// profile/from-post.dom.test.tsx (a mute's line, a block's confirmation and line, the post menu's group). And which
// account the server marks as one the reader may not see (#3387), whose lines unavailable.dom.test.tsx holds.

import { expect, test } from "bun:test";
import { fullHandleOf, handleOf, isUnavailable } from "./account";

test("an account of this server goes by its username alone", () => {
  expect(handleOf({ username: "sora", acct: "sora", domain: "demo.test" })).toBe("@sora");
  expect(handleOf({ username: "sora", acct: "sora" })).toBe("@sora");
});

test("an account of another server goes by its username with its server", () => {
  expect(handleOf({ username: "sora", acct: "sora@photos.example", domain: "photos.example" })).toBe(
    "@sora@photos.example",
  );
});

test("the full handle names the server of every account, this one's too", () => {
  expect(fullHandleOf({ username: "sora", domain: "demo.test" })).toBe("@sora@demo.test");
  expect(fullHandleOf({ username: "sora", domain: "photos.example" })).toBe("@sora@photos.example");
});

test("an account without a confirmed username is named by its domain alone", () => {
  expect(handleOf({ username: "", acct: "", domain: "far.example" })).toBe("far.example");
});

test("an account is unavailable only where the server marks it so", () => {
  expect(isUnavailable({ unavailable: true })).toBe(true);
  expect(isUnavailable({ unavailable: false })).toBe(false);
  expect(isUnavailable({})).toBe(false);
  expect(isUnavailable({ unavailable: undefined })).toBe(false);
});
