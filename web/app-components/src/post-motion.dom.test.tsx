// SPDX-License-Identifier: AGPL-3.0-only

// A post under reduced motion (#3797): its animated custom emoji and its GIFs stand still, but while a pointer
// is over the post or a touch holds it, that post's alone move. Reduced motion is the root's data-motion,
// which the reader's choice puts there; what each part does with it is the design system's.

import { afterEach, expect, test } from "bun:test";
import { cleanup, fireEvent, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Post } from "./post";
import type { PostStatus } from "./status";
import { inLocale, ken, status } from "./test/post";

afterEach(() => {
  cleanup();
  delete document.documentElement.dataset["motion"];
});

const moving = "https://m.example/blobcat.gif";

/** A post with an animated custom emoji in its text and a GIF. */
const animated = (id: string, alt: string): PostStatus =>
  status({
    id,
    content: "<p>Morning :blobcat:</p>",
    emojis: [{ shortcode: "blobcat", url: moving, static_url: "https://m.example/blobcat.png" }],
    media_attachments: [
      {
        id: `g${id}`,
        type: "gifv",
        description: alt,
        url: `https://m.example/${id}.mp4`,
        preview_url: `https://m.example/${id}.webp`,
      },
    ],
  });

/** Two such posts, Lena's and Kenji's, under reduced motion. */
function two() {
  document.documentElement.dataset["motion"] = "reduce";
  inLocale(
    <>
      <Post status={animated("10", "Gulls")} onAction={() => undefined} />
      <Post status={{ ...animated("11", "Waves"), account: ken }} onAction={() => undefined} />
    </>,
  );
  return {
    lena: screen.getByRole("article", { name: "Lena Novak" }),
    kenji: screen.getByRole("article", { name: /^Kenji/ }),
  };
}

/** Whether the emoji of each post offers its moving image, then whether each post's GIF plays by itself. */
const moves = () => {
  const offers = screen
    .getAllByRole("img", { name: ":blobcat:" })
    .map((image) =>
      Array.from(image.parentElement?.getElementsByTagName("source") ?? []).some(
        (source) => source.getAttribute("srcset") === moving,
      ),
    );
  const plays = Array.from(document.getElementsByTagName("video"), (player) => player.hasAttribute("autoplay"));
  return [...offers, ...plays];
};

test("with reduced motion, a post's animated emoji and its GIF stand still", () => {
  two();

  expect(moves()).toEqual([false, false, false, false]);
});

test("a mouse over a post moves that post's emoji and GIF alone, until it leaves", async () => {
  const user = userEvent.setup();
  const { lena, kenji } = two();

  await user.hover(lena);
  expect(moves()).toEqual([true, false, true, false]);

  await user.hover(kenji);
  expect(moves()).toEqual([false, true, false, true]);

  await user.unhover(kenji);
  expect(moves()).toEqual([false, false, false, false]);
});

test("a touch that holds a post moves its emoji and its GIF alone, until it lifts", () => {
  const { lena } = two();

  fireEvent.pointerEnter(lena, { pointerType: "touch" });
  fireEvent.pointerDown(lena, { pointerType: "touch" });
  expect(moves()).toEqual([true, false, true, false]);

  fireEvent.pointerUp(lena, { pointerType: "touch" });
  fireEvent.pointerLeave(lena, { pointerType: "touch" });
  expect(moves()).toEqual([false, false, false, false]);
});
