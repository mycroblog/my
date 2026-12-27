// SPDX-License-Identifier: AGPL-3.0-only

// The page's audio of a route test, which no simulation has: an AudioContext that runs by itself and counts the sounds
// the app plays, with the output each went to. The app keeps the contexts it made for as long as the page lives, and a
// test process is one page for all its files: this stand-in is the only one of the package's tests, whose contexts
// count for the test that runs now, and each test starts the count again with `pageAudio`.

import { onTestFinished } from "bun:test";

/** The outputs of the sounds played since the test began, in their order: a device's ID, or "" for the default. */
let played: string[] = [];

/** A node or a parameter of the audio graph, which takes whatever a sound asks of it. */
function part(): unknown {
  const made: unknown = new Proxy(() => undefined, {
    get: (_target, name) => (name === "then" ? undefined : made),
    set: () => true,
    apply: () => made,
  });
  return made;
}

class PageAudio {
  readonly destination = {};
  readonly currentTime = 0;
  readonly state = "running";
  sinkId = "";
  /** A sound's notes are made together: the first of them counts it. */
  private counted = false;
  resume(): Promise<void> {
    return Promise.resolve();
  }
  setSinkId(id: string): Promise<void> {
    this.sinkId = id;
    return Promise.resolve();
  }
  createOscillator(): unknown {
    if (!this.counted) {
      this.counted = true;
      played.push(this.sinkId);
      queueMicrotask(() => {
        this.counted = false;
      });
    }
    return part();
  }
  createGain(): unknown {
    return part();
  }
}

/** Gives the browser the microphones and the sound outputs of `devices`, each an ID and its name, until the test ends. */
export function audioDevices(devices: Readonly<Partial<Record<"audioinput" | "audiooutput", Record<string, string>>>>) {
  const device = Reflect.get(window, "navigator") as object;
  const before = Object.getOwnPropertyDescriptor(device, "mediaDevices");
  const held = Object.entries(devices).flatMap(([kind, named]) =>
    Object.entries(named).map(([deviceId, label]) => ({ kind, deviceId, label, groupId: "" })),
  );
  Object.defineProperty(device, "mediaDevices", {
    configurable: true,
    value: Object.assign(new EventTarget(), { enumerateDevices: () => Promise.resolve(held) }),
  });
  onTestFinished(() => {
    if (before === undefined) Reflect.deleteProperty(device, "mediaDevices");
    else Object.defineProperty(device, "mediaDevices", before);
  });
}

/** Gives the page audio until the test ends; `sounds()`: the output of each sound the app played, in their order. */
export function pageAudio(): { sounds: () => readonly string[] } {
  played = [];
  Object.assign(globalThis, { AudioContext: PageAudio });
  onTestFinished(() => {
    Reflect.deleteProperty(globalThis, "AudioContext");
  });
  return { sounds: () => played };
}
