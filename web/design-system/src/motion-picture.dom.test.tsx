// SPDX-License-Identifier: AGPL-3.0-only

// A picture that moves only when the reader allows motion (#3782): the animated variant is a source under
// `prefers-reduced-motion: no-preference` in front of the still image; with no animated variant, the still image
// stands alone. The avatar and the banner head show theirs this way.

import { expect, test } from "bun:test";
import { render, screen } from "@testing-library/react";
import { Avatar } from "./avatar";
import { BannerHead } from "./banner-head";

const still = "https://media.example/medium.webp";
const moving = "https://media.example/medium-animated.webp";

/** The motion sources in front of `img`, as media query and address. */
const sources = (img: Element) =>
  [...(img.closest("picture")?.querySelectorAll("source") ?? [])].map((s) => [s.media, s.srcset]);

test("an animated banner offers its moving variant to a reader who allows motion, before the still one", () => {
  render(
    <BannerHead banner={still} bannerAnimated={moving} lead={<span>AC</span>} labelledBy="n" dir="ltr">
      <h2 id="n">Alice Chen</h2>
    </BannerHead>,
  );
  const img = screen.getByRole("region", { name: "Alice Chen" }).querySelector("img");
  expect(img?.getAttribute("src")).toBe(still);
  expect(sources(img as Element)).toEqual([["(prefers-reduced-motion: no-preference)", moving]]);
});

test("an animated avatar offers its moving variant to a reader who allows motion, before the still one", () => {
  render(<Avatar name="Alice Chen" src={still} animatedSrc={moving} size="preview" />);
  const img = screen.getByRole("img", { name: "Alice Chen" }).querySelector("img");
  expect(img?.getAttribute("src")).toBe(still);
  expect(sources(img as Element)).toEqual([["(prefers-reduced-motion: no-preference)", moving]]);
});

test("a still banner and a still avatar are a plain image, with no picture around them", () => {
  render(
    <BannerHead banner={still} lead={<Avatar name="Alice Chen" src={still} size="preview" />} labelledBy="n" dir="ltr">
      <h2 id="n">Alice Chen</h2>
    </BannerHead>,
  );
  const imgs = screen.getByRole("region", { name: "Alice Chen" }).querySelectorAll("img");
  expect(imgs).toHaveLength(2);
  for (const img of imgs) expect(img.closest("picture")).toBeNull();
});
