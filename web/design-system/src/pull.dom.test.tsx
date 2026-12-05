// SPDX-License-Identifier: AGPL-3.0-only

import { afterEach, describe, expect, test } from "bun:test";
import { act, render, screen } from "@testing-library/react";
import { Entry } from "./entry";
import { Feed, FeedItem } from "./feed";
import { FeedPulls } from "./pull";

/** A pull of the test: what it was asked, and its end, which the test settles. */
function puller() {
  const asked: Array<() => void> = [];
  const onPull = () =>
    new Promise<void>((resolve) => {
      asked.push(resolve);
    });
  return { asked, onPull };
}

/** A feed of two posts that `onPull` reads anew, where the app lets feeds be pulled (`on`). */
function feed(onPull: () => Promise<unknown>, on = true) {
  return render(
    <FeedPulls on={on}>
      <Feed label="Home" count={2} more={false} busy={false} onPull={onPull}>
        {["1", "2"].map((id, i) => (
          <FeedItem key={id} id={id} position={i + 1}>
            <Entry>
              <p>Post {id}</p>
            </Entry>
          </FeedItem>
        ))}
      </Feed>
    </FeedPulls>,
  );
}

/** A touch event of `type` with one finger at `y` px, or none (an end). */
function touch(target: Element, type: string, y?: number) {
  const e = new Event(type, { bubbles: true });
  const touches = y === undefined ? [] : [{ clientX: 0, clientY: y }];
  Object.defineProperty(e, "touches", { value: touches });
  act(() => {
    target.dispatchEvent(e);
  });
}

/** A finger on the first post, pulled down by `by` px, then let go. */
function pullDown(by: number) {
  const post = screen.getByText("Post 1");
  touch(post, "touchstart", 0);
  touch(post, "touchmove", by / 2);
  touch(post, "touchmove", by);
  touch(post, "touchend");
}

/** The end of what the pull read, and of the mark's motion as it leaves. */
const settle = () =>
  act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 400));
  });

/** The live region of the pull, which says while the feed is read anew. */
const place = () => document.querySelector('[role="status"][data-feed-pulls]');

afterEach(() => {
  document.documentElement.scrollTop = 0;
});

describe("a feed pulled from the top", () => {
  test("past the threshold, reads the feed anew and says so until it is read", async () => {
    const { asked, onPull } = puller();
    feed(onPull);
    // 200 px is 12.5 rem: half of it past the slop is beyond the threshold.
    pullDown(200);
    expect(asked).toHaveLength(1);
    expect(place()?.textContent).toBe("Loading what’s new…");
    asked[0]?.();
    await settle();
    expect(place()?.textContent).toBe("");
  });

  test("short of the threshold, reads nothing", async () => {
    const { asked, onPull } = puller();
    feed(onPull);
    pullDown(48);
    await settle();
    expect(asked).toHaveLength(0);
  });

  test("away from the top, reads nothing", () => {
    const { asked, onPull } = puller();
    feed(onPull);
    document.documentElement.scrollTop = 300;
    pullDown(200);
    expect(asked).toHaveLength(0);
  });

  test("where the app does not let feeds be pulled (from tablet), reads nothing and holds no place for it", () => {
    const { asked, onPull } = puller();
    feed(onPull, false);
    pullDown(200);
    expect(asked).toHaveLength(0);
    expect(document.querySelector("[data-feed-pulls]")).toBeNull();
  });

  test("with a mouse, reads nothing", () => {
    const { asked, onPull } = puller();
    feed(onPull);
    const post = screen.getByText("Post 1");
    for (const [type, y] of [
      ["pointerdown", 0],
      ["mousedown", 0],
      ["pointermove", 200],
      ["mousemove", 200],
      ["pointerup", 200],
      ["mouseup", 200],
    ] as const)
      act(() => {
        post.dispatchEvent(new MouseEvent(type, { bubbles: true, clientY: y }));
      });
    expect(asked).toHaveLength(0);
  });
});

/** The words of the pull's live region while the feed is read anew. */
const loadingNewer = "Loading what’s new…";

/** The live regions that say the feed is read anew. */
const saying = () => screen.queryAllByRole("status").filter((status) => status.textContent.includes(loadingNewer));

/** The drawings of the mark, in the live regions: one wherever the mark shows. */
const marks = () => screen.queryAllByRole("status").flatMap((status) => [...status.querySelectorAll("svg")]);

/**
 * A feed of `count` posts whose first page is read again behind them (`refreshing`, left out when undefined), where the
 * app lets feeds be pulled or not (`on`), with `onPull` when the test pulls it.
 */
function readAgain({
  count = 2,
  refreshing,
  on = false,
  onPull,
}: {
  count?: number;
  refreshing?: boolean;
  on?: boolean;
  onPull?: () => Promise<unknown>;
}) {
  return (
    <FeedPulls on={on}>
      <Feed
        label="Home"
        count={count}
        more={false}
        busy={false}
        {...(refreshing === undefined ? {} : { refreshing })}
        {...(onPull === undefined ? {} : { onPull })}
      >
        {["1", "2"].slice(0, count).map((id, i) => (
          <FeedItem key={id} id={id} position={i + 1}>
            <Entry>
              <p>Post {id}</p>
            </Entry>
          </FeedItem>
        ))}
      </Feed>
    </FeedPulls>
  );
}

describe("a feed read again behind its entries (refreshing)", () => {
  test("where feeds are not pulled (from tablet), shows the mark above the feed and says politely that it reads what is new", () => {
    render(readAgain({ refreshing: true }));
    const [status] = saying();
    expect(saying()).toHaveLength(1);
    expect(status?.getAttribute("aria-live") ?? "polite").toBe("polite");
    expect(marks()).toHaveLength(1);
    // The mark stands above the feed, before its first entry.
    const feed = screen.getByRole("feed", { name: "Home" });
    expect((status?.compareDocumentPosition(feed) ?? 0) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    // No place for a pull is held where the app does not let feeds be pulled.
    expect(document.querySelector("[data-feed-pulls]")).toBeNull();
  });

  test("where feeds are pulled (a phone), shows the same one mark and words", () => {
    render(readAgain({ refreshing: true, on: true, onPull: () => Promise.resolve() }));
    expect(saying()).toHaveLength(1);
    expect(marks()).toHaveLength(1);
  });

  test("with no entries shown, shows neither the mark nor the words", () => {
    render(readAgain({ refreshing: true, count: 0 }));
    expect(saying()).toHaveLength(0);
    expect(marks()).toHaveLength(0);
  });

  test("left out or false, shows neither, and holds no place for a pull", () => {
    const { rerender } = render(readAgain({}));
    expect(saying()).toHaveLength(0);
    expect(marks()).toHaveLength(0);
    expect(document.querySelector("[data-feed-pulls]")).toBeNull();
    rerender(readAgain({ refreshing: false }));
    expect(saying()).toHaveLength(0);
    expect(marks()).toHaveLength(0);
  });

  test("once the first page is read, the mark and the words go", async () => {
    const { rerender } = render(readAgain({ refreshing: true }));
    expect(saying()).toHaveLength(1);
    rerender(readAgain({ refreshing: false }));
    await settle();
    expect(saying()).toHaveLength(0);
    expect(marks()).toHaveLength(0);
  });

  test("a pull whose read runs with the feed's own read again shares the one mark, which stays until the pull is read", async () => {
    const { asked, onPull } = puller();
    const { rerender } = render(readAgain({ on: true, onPull }));
    pullDown(200);
    expect(asked).toHaveLength(1);
    // The pull reads the first page again: the feed is read again behind its entries meanwhile.
    rerender(readAgain({ refreshing: true, on: true, onPull }));
    expect(saying()).toHaveLength(1);
    expect(marks()).toHaveLength(1);

    rerender(readAgain({ refreshing: false, on: true, onPull }));
    await settle();
    expect(saying()).toHaveLength(1);
    expect(marks()).toHaveLength(1);

    asked[0]?.();
    await settle();
    expect(saying()).toHaveLength(0);
  });
});
