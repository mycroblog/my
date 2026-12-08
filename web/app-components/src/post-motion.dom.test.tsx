// SPDX-License-Identifier: AGPL-3.0-only

// A post under reduced motion (#3797): its animated custom emoji and its GIFs stand still, but while a pointer
// is over the post or a touch holds it, that post's alone move. Reduced motion is the root's data-motion,
// which the reader's choice puts there; what each part does with it is the design system's.

import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, fireEvent, isInaccessible, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Post, type PostProps } from "./post";
import type { PostAccount, PostStatus } from "./status";
import { inLocale, ken, lena, status } from "./test/post";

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

// The author's animated avatar (#3958): it moves where the app moves, and under reduced motion by the same rule as the
// post's emoji and GIFs.

const stillAvatar = "https://toot.example.eu/lena-small.webp";
const movingAvatar = "https://toot.example.eu/lena-small-moving.webp";

/** Lena with an animated avatar: its still rendition, and its moving one. */
const animatedLena: PostAccount = {
  ...lena,
  avatar: { small: { url: stillAvatar }, animated: { small: { url: movingAvatar } } },
};

/** The avatar in `article` whose still image is at `still`: decoration. */
function avatarIn(article: HTMLElement, still: string) {
  const image = within(article)
    .getAllByRole("presentation", { hidden: true })
    .find((found) => found.getAttribute("src") === still);
  if (image === undefined) throw new Error(`test: the post shows no avatar at ${still}`);
  return image;
}

/** Whether the avatar of `article` offers a moving rendition of Lena's in front of its image. */
const avatarMoves = (article: HTMLElement) =>
  Array.from(avatarIn(article, stillAvatar).closest("picture")?.getElementsByTagName("source") ?? []).some(
    (source) => source.getAttribute("srcset") === movingAvatar,
  );

/** Lena's post with her animated avatar and Kenji's beside it, in a timeline or on a page as `props` say. */
function avatars(props: Partial<PostProps> = {}) {
  inLocale(
    <>
      <Post status={status({ account: animatedLena })} onAction={() => undefined} {...props} />
      <Post status={status({ id: "11", account: ken })} onAction={() => undefined} {...props} />
    </>,
  );
  return {
    lena: screen.getByRole("article", { name: "Lena Novak" }),
    kenji: screen.getByRole("article", { name: /^Kenji/ }),
  };
}

describe("the author's animated avatar", () => {
  test("with reduced motion off, it moves in a timeline, a thread and on the post's own page", () => {
    for (const props of [{}, { stamp: false }, { stamp: false, details: <p>Nov 14, 2026</p> }]) {
      cleanup();
      const { lena: shown } = avatars(props);

      expect(avatarMoves(shown)).toBe(true);
    }
  });

  test("with reduced motion off, it moves under a root that says full motion on a device that asks for less", () => {
    const { happyDOM } = window as unknown as { happyDOM: { settings: { device: { prefersReducedMotion: string } } } };
    happyDOM.settings.device.prefersReducedMotion = "reduce";
    try {
      document.documentElement.dataset["motion"] = "full";
      const { lena: shown } = avatars();

      expect(avatarMoves(shown)).toBe(true);
    } finally {
      cleanup();
      happyDOM.settings.device.prefersReducedMotion = "no-preference";
    }
  });

  test("with no word on the root, a device that asks for less motion stills it", () => {
    const { happyDOM } = window as unknown as { happyDOM: { settings: { device: { prefersReducedMotion: string } } } };
    happyDOM.settings.device.prefersReducedMotion = "reduce";
    try {
      const { lena: shown } = avatars();

      expect(avatarMoves(shown)).toBe(false);
    } finally {
      cleanup();
      happyDOM.settings.device.prefersReducedMotion = "no-preference";
    }
  });

  test("with reduced motion on, it stands still on its still image", () => {
    document.documentElement.dataset["motion"] = "reduce";
    const { lena: shown } = avatars();

    expect(avatarMoves(shown)).toBe(false);
    expect(avatarIn(shown, stillAvatar).getAttribute("src")).toBe(stillAvatar);
  });

  test("with reduced motion on, a mouse over its post moves it until the mouse leaves, and a mouse over another does not", async () => {
    const user = userEvent.setup();
    document.documentElement.dataset["motion"] = "reduce";
    const { lena: shown, kenji } = avatars();

    await user.hover(kenji);
    expect(avatarMoves(shown)).toBe(false);
    await user.hover(shown);
    expect(avatarMoves(shown)).toBe(true);
    await user.unhover(shown);
    expect(avatarMoves(shown)).toBe(false);
  });

  test("with reduced motion on, a touch that holds its post moves it until it lifts, leaves or is taken for a scroll", () => {
    document.documentElement.dataset["motion"] = "reduce";
    const { lena: shown } = avatars();

    fireEvent.pointerDown(shown, { pointerType: "touch" });
    expect(avatarMoves(shown)).toBe(true);
    fireEvent.pointerUp(shown, { pointerType: "touch" });
    expect(avatarMoves(shown)).toBe(false);

    fireEvent.pointerEnter(shown, { pointerType: "touch" });
    expect(avatarMoves(shown)).toBe(true);
    fireEvent.pointerLeave(shown, { pointerType: "touch" });
    expect(avatarMoves(shown)).toBe(false);

    fireEvent.pointerDown(shown, { pointerType: "touch" });
    fireEvent.pointerCancel(shown, { pointerType: "touch" });
    expect(avatarMoves(shown)).toBe(false);
  });

  test("on the post's own page under reduced motion, it moves only while hovered, as in a timeline", async () => {
    const user = userEvent.setup();
    document.documentElement.dataset["motion"] = "reduce";
    const { lena: shown } = avatars({ stamp: false });

    expect(avatarMoves(shown)).toBe(false);
    await user.hover(shown);
    expect(avatarMoves(shown)).toBe(true);
  });

  test("a still avatar shows its one image as before, whatever the motion and the pointer", async () => {
    const user = userEvent.setup();
    for (const motion of ["full", "reduce"]) {
      cleanup();
      document.documentElement.dataset["motion"] = motion;
      const { kenji } = avatars();
      await user.hover(kenji);

      const image = avatarIn(kenji, "https://my.example/kenji.webp");
      expect(image.closest("picture")?.getElementsByTagName("source").length ?? 0).toBe(0);
      expect(isInaccessible(image)).toBe(true);
    }
  });

  test("an animated avatar whose moving renditions are absent shows its still image as before", () => {
    const { animated: _, ...stillOnly } = animatedLena.avatar ?? { small: { url: stillAvatar } };
    inLocale(<Post status={status({ account: { ...lena, avatar: stillOnly } })} onAction={() => undefined} />);
    const shown = screen.getByRole("article", { name: "Lena Novak" });

    const image = avatarIn(shown, stillAvatar);
    expect(image.closest("picture")?.getElementsByTagName("source").length ?? 0).toBe(0);
    expect(isInaccessible(image)).toBe(true);
  });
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
