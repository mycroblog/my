// SPDX-License-Identifier: AGPL-3.0-only

// The still of a video file (ADR-0005 §9): what it is drawn from and how large, and that a video the browser cannot
// read, one without a picture, one that takes too long and an aborted one give none. Bun has no DOM, so the test's
// video and canvas stand in for the page's.

import { afterEach, beforeEach, expect, jest, spyOn, test } from "bun:test";
import { videoFrame } from "./video-frame";

/** How the test's video answers: its size and length, and whether it loads, fails, or never answers. */
type Answer = { width: number; height: number; duration: number; loads: "yes" | "no" | "never" };

const real = globalThis.document;
let answer: Answer;
let seeks: number[];
let drawn: { width: number; height: number; type: string }[];
let released: string[];
let urls: { mockRestore: () => void }[];

class FakeVideo extends EventTarget {
  muted = false;
  playsInline = false;
  preload = "";
  get videoWidth() {
    return answer.width;
  }
  get videoHeight() {
    return answer.height;
  }
  get duration() {
    return answer.duration;
  }
  set src(_: string) {
    if (answer.loads === "never") return;
    const event = answer.loads === "yes" ? "loadeddata" : "error";
    queueMicrotask(() => this.dispatchEvent(new Event(event)));
  }
  set currentTime(at: number) {
    seeks.push(at);
    queueMicrotask(() => this.dispatchEvent(new Event("seeked")));
  }
  removeAttribute(name: string) {
    released.push(name);
  }
  load() {
    released.push("load");
  }
}

const fakeCanvas = () => ({
  width: 0,
  height: 0,
  getContext: () => ({ drawImage: () => undefined }),
  toBlob(done: (blob: Blob | null) => void, type: string) {
    drawn.push({ width: this.width, height: this.height, type });
    done(new Blob(["frame"], { type }));
  },
});

beforeEach(() => {
  answer = { width: 640, height: 360, duration: 12, loads: "yes" };
  seeks = [];
  drawn = [];
  released = [];
  urls = [
    spyOn(URL, "createObjectURL").mockReturnValue("blob:video"),
    spyOn(URL, "revokeObjectURL").mockImplementation((url: string) => void released.push(url)),
  ];
  globalThis.document = {
    createElement: (name: string) => (name === "video" ? new FakeVideo() : fakeCanvas()),
  } as unknown as Document;
});

afterEach(() => {
  globalThis.document = real;
  for (const spy of urls) spy.mockRestore();
});

const file = new Blob(["video"], { type: "video/mp4" });
const maxPixels = 1920 * 1080;

test("the frame is a JPEG of the video's own size, taken half a second in, and the file is let go", async () => {
  const frame = await videoFrame(file, { maxPixels });
  expect(frame?.type).toBe("image/jpeg");
  expect(drawn).toEqual([{ width: 640, height: 360, type: "image/jpeg" }]);
  expect(seeks).toEqual([0.5]);
  expect(released).toEqual(["src", "load", "blob:video"]);
});

test("a larger video is scaled down to the area, its proportions kept, upright or not", async () => {
  answer = { ...answer, width: 3840, height: 2160 };
  await videoFrame(file, { maxPixels });
  answer = { ...answer, width: 2160, height: 3840 };
  await videoFrame(file, { maxPixels });
  expect(drawn.map(({ width, height }) => [width, height])).toEqual([
    [1920, 1080],
    [1080, 1920],
  ]);
});

test("a short video gives its middle, and one of unknown length its first frame", async () => {
  answer = { ...answer, duration: 0.4 };
  await videoFrame(file, { maxPixels });
  answer = { ...answer, duration: Infinity };
  await videoFrame(file, { maxPixels });
  expect(seeks).toEqual([0.2]);
  expect(drawn).toHaveLength(2);
});

test("a video the browser cannot read, or without a picture, gives none", async () => {
  answer = { ...answer, loads: "no" };
  expect(await videoFrame(file, { maxPixels })).toBeUndefined();
  answer = { ...answer, loads: "yes", width: 0, height: 0 };
  expect(await videoFrame(file, { maxPixels })).toBeUndefined();
  expect(drawn).toEqual([]);
  expect(released.filter((r) => r === "blob:video")).toHaveLength(2);
});

test("a video that takes too long gives none", async () => {
  answer = { ...answer, loads: "never" };
  jest.useFakeTimers();
  try {
    const frame = videoFrame(file, { maxPixels });
    jest.advanceTimersByTime(10_000);
    expect(await frame).toBeUndefined();
  } finally {
    jest.useRealTimers();
  }
});

test("an abort while the video is read, or before, gives none", async () => {
  answer = { ...answer, loads: "never" };
  const leaving = new AbortController();
  const frame = videoFrame(file, { maxPixels, signal: leaving.signal });
  leaving.abort();
  expect(await frame).toBeUndefined();
  expect(await videoFrame(file, { maxPixels, signal: leaving.signal })).toBeUndefined();
  expect(drawn).toEqual([]);
});
