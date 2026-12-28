// SPDX-License-Identifier: AGPL-3.0-only

// Reduced motion as the app sets it (#3797): the root's data-motion, which the reader's choice puts there, else the
// device's prefers-reduced-motion. Under it an animated image stands still (a custom emoji, an animated avatar, a GIF)
// and the screens change without a transition, but for what lets its images move: always (the profile's head), or
// while a pointer is over an entry or a touch holds it. That a choice reaches the root is @my/platform's test.

import { afterEach, describe, expect, jest, test } from "bun:test";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Avatar } from "./avatar";
import { CustomEmoji } from "./content";
import { Entry } from "./entry";
import { MediaGrid, type MediaItem } from "./media";
import { transitionTypes } from "./motion";
import { ImagesMove, motionReduced, useImagesMove, useMotionReduced } from "./reduced-motion";

const still = "https://m.example/blobcat.png";
const moving = "https://m.example/blobcat.gif";
const gif: MediaItem = {
  id: "g",
  kind: "gifv",
  src: "https://m.example/g-still.webp",
  alt: "Gulls",
  href: "https://m.example/g.mp4",
};

/** Sets the root's motion as the app does from the reader's choice; null takes it away. */
function rootMotion(motion: "reduce" | "full" | null) {
  if (motion === null) delete document.documentElement.dataset["motion"];
  else document.documentElement.dataset["motion"] = motion;
}

/** The device's prefers-reduced-motion, as happy-dom's media queries answer it. */
function deviceReduces(reduce: boolean) {
  const { happyDOM } = window as unknown as { happyDOM: { settings: { device: { prefersReducedMotion: string } } } };
  happyDOM.settings.device.prefersReducedMotion = reduce ? "reduce" : "no-preference";
}

afterEach(() => {
  // The parts go first, so that none hears the root change back.
  cleanup();
  rootMotion(null);
  deviceReduces(false);
});

/**
 * The moving images offered in front of the image named `name` (an avatar is named on its frame, around its image):
 * the addresses of its sources.
 */
const offered = (name: string, index = 0) => {
  const named = screen.getAllByRole("img", { name })[index];
  const image = named?.tagName === "IMG" ? named : named?.querySelector("img");
  const around = image?.closest("picture") ?? image?.parentElement;
  return Array.from(around?.getElementsByTagName("source") ?? [], (source) => source.getAttribute("srcset"));
};

/** Whether the GIF `player` plays by itself. */
const autoplays = (player: Element | undefined) => player?.hasAttribute("autoplay") ?? false;
const players = () => Array.from(document.getElementsByTagName("video"));

const emoji = <CustomEmoji shortcode="blobcat" url={moving} staticUrl={still} />;
const avatar = (
  <Avatar name="Alice Chen" src="https://m.example/a.webp" animatedSrc="https://m.example/a.gif" size="preview" />
);

describe("whether motion is reduced", () => {
  test("the root says it, whatever the device asks", () => {
    rootMotion("reduce");
    expect(motionReduced()).toBe(true);

    deviceReduces(true);
    rootMotion("full");
    expect(motionReduced()).toBe(false);
  });

  test("without a word on the root, the device says it", () => {
    expect(motionReduced()).toBe(false);

    deviceReduces(true);

    expect(motionReduced()).toBe(true);
  });

  test("it reads the root of the document it is given", () => {
    const other = document.implementation.createHTMLDocument("other");
    other.documentElement.dataset["motion"] = "reduce";

    expect(motionReduced(other)).toBe(true);
    expect(motionReduced()).toBe(false);
  });

  test("a part hears a change of the root's motion, as another tab's choice makes it", async () => {
    function Says() {
      return <p>{useMotionReduced() ? "still" : "moving"}</p>;
    }
    rootMotion("full");
    render(<Says />);
    expect(screen.getByText("moving")).not.toBeNull();

    // The root changes outside React, and the part hears it after: the act waits for that.
    await act(async () => {
      rootMotion("reduce");
      await Promise.resolve();
    });

    expect(await screen.findByText("still")).not.toBeNull();
  });
});

describe("with reduce", () => {
  test("an animated custom emoji and an animated avatar stand still: no moving image is offered", () => {
    rootMotion("reduce");

    render(
      <p>
        {emoji}
        {avatar}
      </p>,
    );

    expect(offered(":blobcat:")).toEqual([]);
    expect(screen.getByRole("img", { name: ":blobcat:" }).getAttribute("src")).toBe(still);
    expect(offered("Alice Chen")).toEqual([]);
  });

  test("inside what lets its images move, they move", () => {
    rootMotion("reduce");

    render(
      <ImagesMove>
        <p>
          {emoji}
          {avatar}
        </p>
      </ImagesMove>,
    );

    expect(offered(":blobcat:")).toEqual([moving]);
    expect(offered("Alice Chen")).toEqual(["https://m.example/a.gif"]);
  });

  test("what lets them move only when asked lets them stand still otherwise, unless a part around it lets them move", () => {
    rootMotion("reduce");
    function Says() {
      return <span>{useImagesMove() ? "may move" : "stands still"}</span>;
    }

    render(
      <>
        <ImagesMove when={false}>
          <p>
            <Says />
            {emoji}
          </p>
        </ImagesMove>
        <ImagesMove>
          <ImagesMove when={false}>
            <p>
              <Says />
              {emoji}
            </p>
          </ImagesMove>
        </ImagesMove>
      </>,
    );

    expect(screen.getAllByText(/^(may move|stands still)$/).map((said) => said.textContent)).toEqual([
      "stands still",
      "may move",
    ]);
    expect(offered(":blobcat:", 0)).toEqual([]);
    expect(offered(":blobcat:", 1)).toEqual([moving]);
  });

  test("a GIF stands on its first frame, and plays inside what lets its images move", () => {
    rootMotion("reduce");

    render(
      <>
        <MediaGrid items={[gif]} onOpen={() => undefined} />
        <ImagesMove>
          <MediaGrid items={[{ ...gif, id: "h" }]} onOpen={() => undefined} />
        </ImagesMove>
      </>,
    );

    const [outside, inside] = players();
    expect(autoplays(outside)).toBe(false);
    expect(autoplays(inside)).toBe(true);
  });

  test("a change of screen makes no transition", () => {
    rootMotion("reduce");

    for (const kind of ["push", "pop", "modal"] as const) expect(transitionTypes(kind)).toBe(false);
  });

  test("a moving emoji stops when the root says reduce after it was drawn", async () => {
    rootMotion("full");
    render(<p>{emoji}</p>);
    expect(offered(":blobcat:")).toEqual([moving]);

    await act(async () => {
      rootMotion("reduce");
      await Promise.resolve();
    });

    await waitFor(() => {
      expect(offered(":blobcat:")).toEqual([]);
    });
  });
});

describe("with don't reduce, on a device that asks for reduced motion", () => {
  test("everything moves: the emoji, the avatar, the GIF and the transitions", () => {
    deviceReduces(true);
    rootMotion("full");

    render(
      <>
        <p>
          {emoji}
          {avatar}
        </p>
        <MediaGrid items={[gif]} onOpen={() => undefined} />
      </>,
    );

    expect(offered(":blobcat:")).toEqual([moving]);
    expect(offered("Alice Chen")).toEqual(["https://m.example/a.gif"]);
    expect(autoplays(players()[0])).toBe(true);
    expect(transitionTypes("push")).toEqual(["push"]);
  });
});

describe("an entry whose images move while it is hovered", () => {
  /** Two entries, each with its emoji and its GIF, under reduce. */
  function two() {
    rootMotion("reduce");
    render(
      <>
        <Entry labelledBy="first" movesWhileHovered>
          <span id="first">First</span>
          {emoji}
          <MediaGrid items={[gif]} onOpen={() => undefined} />
        </Entry>
        <Entry labelledBy="second" movesWhileHovered>
          <span id="second">Second</span>
          {emoji}
          <MediaGrid items={[{ ...gif, id: "h" }]} onOpen={() => undefined} />
        </Entry>
      </>,
    );
    return { first: screen.getByRole("article", { name: "First" }) };
  }

  /** Which of the two entries' emoji and GIFs move. */
  const moves = () => [
    offered(":blobcat:", 0).length > 0,
    offered(":blobcat:", 1).length > 0,
    autoplays(players()[0]),
    autoplays(players()[1]),
  ];

  test("at rest they stand still", () => {
    two();

    expect(moves()).toEqual([false, false, false, false]);
  });

  test("a mouse over one moves its emoji and its GIF alone, until it leaves", async () => {
    const user = userEvent.setup();
    const { first } = two();

    await user.hover(first);
    expect(moves()).toEqual([true, false, true, false]);

    await user.unhover(first);
    expect(moves()).toEqual([false, false, false, false]);
  });

  test("a touch that holds one moves them, from its pointerdown to its pointerup", () => {
    const { first } = two();

    fireEvent.pointerDown(first, { pointerType: "touch" });
    expect(moves()).toEqual([true, false, true, false]);

    jest.useFakeTimers();
    try {
      fireEvent.pointerUp(first, { pointerType: "touch" });
      expect(moves()).toEqual([false, false, false, false]);
    } finally {
      // React Aria hears no mouse for 500 ms after a touch, in every test of the process: that ends here.
      act(() => {
        jest.advanceTimersByTime(500);
      });
      jest.useRealTimers();
    }
  });

  test("a touch that the browser takes over for a scroll stills them", () => {
    const { first } = two();

    fireEvent.pointerDown(first, { pointerType: "touch" });
    fireEvent.pointerCancel(first, { pointerType: "touch" });

    expect(moves()).toEqual([false, false, false, false]);
  });

  test("a pen that hovers moves them as a mouse does", () => {
    const { first } = two();

    fireEvent.pointerEnter(first, { pointerType: "pen" });
    expect(moves()).toEqual([true, false, true, false]);

    fireEvent.pointerLeave(first, { pointerType: "pen" });
    expect(moves()).toEqual([false, false, false, false]);
  });

  test("an entry that does not ask for it stands still under the mouse", async () => {
    const user = userEvent.setup();
    rootMotion("reduce");
    render(
      <Entry labelledBy="plain">
        <span id="plain">Plain</span>
        {emoji}
      </Entry>,
    );

    await user.hover(screen.getByRole("article", { name: "Plain" }));

    expect(offered(":blobcat:")).toEqual([]);
  });
});
