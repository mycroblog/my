// SPDX-License-Identifier: AGPL-3.0-only

import { expect, test } from "bun:test";
import { instanceOf } from "../test/server";
import { accountOffer, landingFeatures } from "./landing";

test("a server that takes new accounts offers to ask for one, with what an account takes but in open mode", () => {
  expect(accountOffer("open")).toEqual({ signUp: "app.landing_sign_up" });
  expect(accountOffer("approval")).toEqual({ signUp: "app.landing_sign_up", note: "app.landing_approval" });
  expect(accountOffer("invite")).toEqual({ signUp: "app.landing_sign_up_invite", note: "app.landing_invite" });
});

test("a server closed to new accounts offers no account, and says it takes none", () => {
  expect(accountOffer("closed")).toEqual({ note: "app.landing_closed" });
});

test("the landing page's tiles name what every server has, then what is on here", async () => {
  const keys = async (server: Parameters<typeof instanceOf>[0]) =>
    landingFeatures(await instanceOf(server)).map((f) => f.key);
  expect(await keys({})).toEqual(["polls", "cw", "quotes", "articles"]);
  expect(await keys({ search: { posts: true }, translation: { provider: "answers" } })).toEqual([
    "polls",
    "cw",
    "quotes",
    "articles",
    "search",
    "translation",
  ]);
});
