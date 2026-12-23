// SPDX-License-Identifier: AGPL-3.0-only
// How the browser is asked for the microphone (ADR-0101 §7).
import { expect, test } from "bun:test";
import { takeMicrophone } from "./browser";
import { rejection } from "./test/fake";

const processing = { noiseSuppression: false, autoGainControl: true, echoCancellation: true };
const exactly = {
  noiseSuppression: { exact: false },
  autoGainControl: { exact: true },
  echoCancellation: { exact: true },
};

/** Media devices whose requests fail in turn with `errors`, by name, and then succeed. */
function devices(...errors: string[]) {
  const asked: (MediaStreamConstraints | undefined)[] = [];
  const stream = {} as MediaStream;
  const getUserMedia = (constraints?: MediaStreamConstraints) => {
    asked.push(constraints);
    const name = errors.shift();
    return name === undefined ? Promise.resolve(stream) : Promise.reject(new DOMException("refused", name));
  };
  return { asked, stream, getUserMedia };
}

test("the microphone is asked for with exactly the chosen processing, on the chosen input", async () => {
  const media = devices();
  expect(await takeMicrophone(media, "", processing)).toBe(media.stream);
  await takeMicrophone(media, "mic-2", processing);
  expect(media.asked).toEqual([
    { audio: exactly, video: false },
    { audio: { ...exactly, deviceId: { exact: "mic-2" } }, video: false },
  ]);
});

test("an input that cannot do the processing is taken with what it can do", async () => {
  const media = devices("OverconstrainedError");
  expect(await takeMicrophone(media, "mic-2", processing)).toBe(media.stream);
  expect(media.asked.at(-1)).toEqual({ audio: { ...processing, deviceId: { exact: "mic-2" } }, video: false });
});

test("a missing input and a refused permission reject", async () => {
  const missing = devices("OverconstrainedError", "OverconstrainedError");
  expect(await rejection(takeMicrophone(missing, "mic-9", processing))).toMatchObject({ name: "OverconstrainedError" });
  const refused = devices("NotAllowedError");
  expect(await rejection(takeMicrophone(refused, "", processing))).toMatchObject({ name: "NotAllowedError" });
  expect(refused.asked).toHaveLength(1);
});
