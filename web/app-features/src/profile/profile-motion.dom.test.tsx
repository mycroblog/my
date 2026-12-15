// SPDX-License-Identifier: AGPL-3.0-only

// A profile under reduced motion (#3797): the reader went to see that person, so the head's avatar, header and the
// custom emoji of the name, the bio and the fields move even where everything else stands still.

import { afterEach, expect, onTestFinished, test } from "bun:test";
import type { components } from "@mycroblog/mykit";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { fakeData, renderFeature } from "../test/feature";
import { Profile } from "./profile";
import { loadProfile } from "./load";

type Account = components["schemas"]["Account"];

afterEach(() => {
  cleanup();
  delete document.documentElement.dataset["motion"];
});

const moving = "https://m.example/blobcat.gif";
/** The renditions of an animated image named `name`: its still ones, and its moving ones. */
const animated = (name: string) => ({
  small: { url: `https://m.example/${name}-small.webp` },
  medium: { url: `https://m.example/${name}-medium.webp` },
  large: { url: `https://m.example/${name}-large.png` },
  animated: {
    small: { url: `https://m.example/${name}-moving-small.webp` },
    medium: { url: `https://m.example/${name}-moving-medium.webp` },
    large: { url: `https://m.example/${name}-moving-large.gif` },
  },
});

/** Hana's account with an animated avatar and header, and an animated emoji in the name, the bio and a field. */
const moves = (account: Account): Account => ({
  ...account,
  display_name: "Hana :blobcat:",
  note: "<p>Bread :blobcat:</p>",
  fields: [{ name: "Mood", value: "<p>:blobcat:</p>" }],
  emojis: [{ shortcode: "blobcat", url: moving, static_url: "https://m.example/blobcat.png" }],
  avatar: animated("avatar"),
  header: animated("header"),
});

test("under reduce, the profile's avatar, header, and the emoji of its name, bio and fields still move", async () => {
  // The server's answers reach the screen when they come, not inside an act() of the test.
  const environment = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean };
  const wrapped = environment.IS_REACT_ACT_ENVIRONMENT;
  environment.IS_REACT_ACT_ENVIRONMENT = false;
  onTestFinished(() => {
    if (wrapped === undefined) delete environment.IS_REACT_ACT_ENVIRONMENT;
    else environment.IS_REACT_ACT_ENVIRONMENT = wrapped;
  });
  document.documentElement.dataset["motion"] = "reduce";
  const { fake, data } = fakeData();
  fake.script("GET /accounts/lookup", { change: moves });
  fake.script("GET /accounts/{id}", { change: moves });

  await loadProfile(data, "hana");
  renderFeature(data, <Profile acct="hana" />);
  const head = await waitFor(() => screen.getByRole("region", { name: /^Hana/ }));

  const offered = Array.from(head.getElementsByTagName("source"), (source) => source.getAttribute("srcset") ?? "");
  expect(offered.some((srcset) => srcset.includes("avatar-moving"))).toBe(true);
  expect(offered.some((srcset) => srcset.includes("header-moving"))).toBe(true);
  // The name, the bio and the field.
  expect(within(head).getAllByRole("img", { name: ":blobcat:" })).toHaveLength(3);
  expect(offered.filter((srcset) => srcset === moving)).toHaveLength(3);
});
