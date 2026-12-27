// SPDX-License-Identifier: AGPL-3.0-only

// The parts of a voice chat room (voice.tsx) with reduced motion, as the catalog's tests run: a speaking
// participant's ring stands still; reactions fade in place and leave once done; and a press over a reaction reaches
// what is under it. And the room's foot: the next hand takes no press at once, what the call goes through is said in
// view and moves no one, and the sound settings are a sheet or a popover by the width. Neither simulation runs CSS, so this is read in a browser; the motion itself is the stories'.

import type { Locator } from "@playwright/test";
import { boxesAtRest } from "../boxes";
import { expect, minimum, pc, test } from "../test";

const stage = "design-system-voice-chat--stage-tiles";
const moving = "design-system-voice-chat--reactions-moving";
const still = "design-system-voice-chat--reactions";

/** A height that holds the whole stage and the reactions over it in the viewport. */
const height = 1200;

/** How many animations run on the element and inside it. */
const running = (part: Locator): Promise<number> =>
  part.evaluate(
    (element) => element.getAnimations({ subtree: true }).filter((motion) => motion.playState === "running").length,
  );

/** A sample of where a part stands and how much of it shows: its top, and the opacity it is painted with. */
type Sample = { top: number; opacity: number };

/** Samples of `part`, one a frame for `frames` frames, read in the page so that no round trip spaces them. */
const samples = (part: Locator, frames: number): Promise<Sample[]> =>
  part.evaluate(
    (element, count) =>
      new Promise<Sample[]>((resolve) => {
        const read = (): Sample => {
          let opacity = 1;
          for (let at: Element | null = element; at !== null; at = at.parentElement)
            opacity *= Number(getComputedStyle(at).opacity);
          return { top: element.getBoundingClientRect().top, opacity };
        };
        const taken: Sample[] = [];
        const next = () => {
          taken.push(read());
          if (taken.length >= count) resolve(taken);
          else requestAnimationFrame(next);
        };
        requestAnimationFrame(next);
      }),
    frames,
  );

/** How far the part moved up or down over the samples, in CSS px. */
const travel = (taken: Sample[]): number => {
  const tops = taken.map((sample) => sample.top);
  return Math.max(...tops) - Math.min(...tops);
};

/** How far the part's opacity changed over the samples. */
const fading = (taken: Sample[]): number => {
  const opacities = taken.map((sample) => sample.opacity);
  return Math.max(...opacities) - Math.min(...opacities);
};

test("a speaking participant's ring stands still with reduced motion", async ({ page, open }) => {
  const speaking = page.getByRole("button", { name: "Mika, Host, Speaking", exact: true });
  const speakingWithoutImage = page.getByRole("button", { name: "Aoi Tanaka, Speaking", exact: true });

  await open(stage, { height });
  await expect(speaking).toBeVisible();
  await expect.poll(() => running(speaking)).toBe(0);
  await expect.poll(() => running(speakingWithoutImage)).toBe(0);
});

test("with reduced motion a reaction fades in place, and leaves once done", async ({ page, open }) => {
  await open(moving, { height });
  // The second reaction of the story, there from its first draw; the same emoji comes again seconds later.
  const reaction = page.getByText("😂", { exact: true });
  await expect(reaction).toBeAttached();
  const first = await reaction.elementHandle();

  const taken = await samples(reaction, 30);
  expect(travel(taken)).toBeLessThan(0.5);
  expect(fading(taken)).toBeGreaterThan(0.05);
  // The story drops a reaction once the flow says it is done: its fade, which the test ends at once, on the reaction
  // or on what holds it.
  await reaction.evaluate((element) => {
    for (const motion of document.getAnimations()) {
      const target = motion.effect instanceof KeyframeEffect ? motion.effect.target : null;
      const ends = motion.effect?.getComputedTiming().endTime !== Infinity;
      if (ends && target !== null && (target.contains(element) || element.contains(target))) motion.finish();
    }
  });
  await expect.poll(() => first.evaluate((element) => element.isConnected)).toBe(false);
});

test("the next hand takes no press for half a second after it takes the place of the one answered", async ({
  page,
  open,
}) => {
  // The guard is an animation of the row that takes its presses away: each stands still until the test ends it.
  await page.addInitScript(() => {
    const animate: Element["animate"] = Reflect.get(Element.prototype, "animate");
    Element.prototype.animate = function held(this: Element, ...given: Parameters<Element["animate"]>) {
      const motion = animate.apply(this, given);
      if (this.tagName === "LI") motion.pause();
      return motion;
    };
  });
  await page.clock.install();
  await open("design-system-voice-chat--hands-raised", { height });
  const row = page.getByRole("list", { name: "Raised hands", exact: true }).getByRole("listitem");
  const letSpeak = (name: string) => row.getByRole("button", { name: `Let speak: ${name}`, exact: true });
  /** What a press at the middle of the button hits: the button itself, or something else. */
  const takesPress = (button: Locator) =>
    button.evaluate((element) => {
      const box = element.getBoundingClientRect();
      const hit = document.elementFromPoint(box.left + box.width / 2, box.top + box.height / 2);
      return hit !== null && element.contains(hit);
    });
  /** Ends the row's guard, which must be the half second asked for; how long it was. */
  const endGuard = () =>
    row.evaluate((element) => {
      const guards = element.getAnimations().filter((motion) => motion.playState === "paused");
      for (const guard of guards) guard.finish();
      return guards.map((guard) => guard.effect?.getComputedTiming().duration);
    });

  await expect(letSpeak("Ren")).toBeVisible();
  await endGuard();
  await letSpeak("Ren").click();
  // The story answers after 600 ms; the row then keeps its place for 3 seconds.
  await page.clock.runFor(700);
  await expect(row).toContainText("Can speak now");
  await page.clock.runFor(3_100);
  const next = letSpeak("Alexandria Montgomery-Whitfield");
  await expect(next).toBeVisible();
  await expect.poll(() => takesPress(next)).toBe(false);
  await expect.poll(endGuard).toEqual([500]);
  await expect.poll(() => takesPress(next)).toBe(true);
});

const listening = "screens-voice-chat-rooms--listening";
const reconnecting = "screens-voice-chat-rooms--reconnecting";

test("what the call goes through is said in view at any scroll position, and moves no participant", async ({
  page,
  open,
}) => {
  const view = { width: minimum, height: 640 };
  const people = {
    speakers: page.getByRole("main").getByRole("list", { name: "Speakers", exact: true }),
    listeners: page.getByRole("main").getByRole("list", { name: "Listeners", exact: true }),
  };
  await open(listening, view);
  await expect(people.listeners).toBeVisible();
  const quiet = await boxesAtRest(people);

  await open(reconnecting, view);
  /** The lines that say it for the eye, besides the page's live region: whether each is whole in view, over the rest. */
  const inView = () =>
    page
      .getByRole("main")
      .getByText(/^The connection was lost\. Reconnecting…$/)
      .evaluateAll((lines) =>
        lines
          .filter((line) => line.closest('[role="status"]') === null)
          .map((line) => {
            const box = line.getBoundingClientRect();
            const top = document.elementFromPoint(box.left + box.width / 2, box.top + box.height / 2);
            return box.top >= 0 && box.bottom <= window.innerHeight && top !== null && line.contains(top);
          }),
      );
  await expect.poll(inView).toEqual([true]);
  const lost = await boxesAtRest(people);
  expect(lost.speakers.top).toBeCloseTo(quiet.speakers.top, 0);
  expect(lost.listeners.top).toBeCloseTo(quiet.listeners.top, 0);

  const scrolled = await page.evaluate(() => {
    window.scrollTo(0, document.documentElement.scrollHeight);
    return window.scrollY;
  });
  expect(scrolled).toBeGreaterThan(0);
  await expect.poll(inView).toEqual([true]);
});

test("the sound settings are a sheet across a phone, and a popover over the room on a wider screen", async ({
  page,
  open,
}) => {
  const settings = page.getByRole("dialog", { name: "Sound settings", exact: true });
  await open("screens-voice-chat-rooms--sound-settings", { width: minimum, height: 640 });
  await expect(settings).toBeVisible();
  const phone = await boxesAtRest({ settings });
  expect(phone.settings.width).toBeCloseTo(minimum, 0);
  expect(phone.settings.bottom).toBeCloseTo(640, 0);

  await open("screens-voice-chat-rooms--sound-settings", { width: pc, height: 900 });
  await expect(settings).toBeVisible();
  const wide = await boxesAtRest({
    settings,
    controls: page.getByRole("toolbar", { name: "Room controls", exact: true, includeHidden: true }),
  });
  expect(wide.settings.width).toBeLessThan(pc / 2);
  expect(wide.settings.bottom).toBeLessThanOrEqual(wide.controls.top + 1);
});

test("a press over a reaction reaches what is under it", async ({ page, open }) => {
  await open(still, { height });
  const reaction = page.getByText("👏", { exact: true });
  await expect(reaction).toBeVisible();

  // What a press at the reaction's centre hits is outside the reactions' layer.
  await expect
    .poll(() =>
      reaction.evaluate((element) => {
        const layer = element.closest('[aria-hidden="true"]');
        const box = element.getBoundingClientRect();
        const top = document.elementFromPoint(box.left + box.width / 2, box.top + box.height / 2);
        return { layer: layer !== null, hitInLayer: top !== null && layer?.contains(top) === true };
      }),
    )
    .toEqual({ layer: true, hitInLayer: false });
});
