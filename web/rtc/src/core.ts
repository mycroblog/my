// SPDX-License-Identifier: AGPL-3.0-only
// What every kind of RoomSession shares: its listeners and the snapshot of what they heard, the periodic sample of
// the quality, the output device, and the microphone: taken from the input the user chose (the default until they
// choose one), and taken again when its device goes away (the track ends, or the device is no longer among the inputs
// after a `devicechange`), from the default when the chosen input is the one that went away.
import { qualityInterval as defaultQualityInterval, type LossCounters, qualityOf } from "./quality";
import { sameSessions } from "./talking";
import {
  fullProcessing,
  type ConnectionQuality,
  type MicrophoneProcessing,
  type ParticipantLink,
  type RoomConnection,
  type RoomEnvironment,
  type RoomSessionEvents,
  type RoomSessionFailure,
  type RoomSessionSnapshot,
} from "./types";

export function warn(message: string, error: unknown): void {
  console.warn("rtc: %s", message, error);
}

/** Whether `error` is the browser's refusal to play audio without a gesture. */
function isAutoplayBlock(error: unknown): boolean {
  return error instanceof DOMException && error.name === "NotAllowedError";
}

type Listeners = { [E in keyof RoomSessionEvents]: Set<RoomSessionEvents[E]> };

function sameLinks(a: readonly ParticipantLink[], b: readonly ParticipantLink[]): boolean {
  return (
    a.length === b.length && a.every((link, i) => link.session === b.at(i)?.session && link.state === b.at(i)?.state)
  );
}

/** The listeners and the snapshot of one session. */
export class SessionCore {
  readonly environment: RoomEnvironment;
  readonly #listeners: Listeners = {
    connection: new Set(),
    talking: new Set(),
    level: new Set(),
    playbackBlocked: new Set(),
    inputDevice: new Set(),
    quality: new Set(),
    failed: new Set(),
  };
  #snapshot: RoomSessionSnapshot = {
    connection: { state: "connecting", participants: [] },
    talking: new Set(),
    playbackBlocked: false,
    microphone: false,
    inputDevice: "",
    quality: null,
    failure: null,
  };
  #qualityTimer: ReturnType<typeof setInterval> | undefined;
  readonly #lossCounters: LossCounters = new Map();
  #closed = false;

  constructor(environment: RoomEnvironment) {
    this.environment = environment;
  }

  /** Whether the session closed; a method, so that it is read again after an await. */
  closed(): boolean {
    return this.#closed;
  }

  snapshot(): RoomSessionSnapshot {
    return this.#snapshot;
  }

  on<E extends keyof RoomSessionEvents>(event: E, listener: RoomSessionEvents[E]): () => void {
    const listeners = this.#listeners[event] as Set<RoomSessionEvents[E]>;
    listeners.add(listener);
    return () => {
      listeners.delete(listener);
    };
  }

  #emit<E extends keyof RoomSessionEvents>(event: E, ...args: Parameters<RoomSessionEvents[E]>): void {
    for (const listener of [...(this.#listeners[event] as Set<(...a: Parameters<RoomSessionEvents[E]>) => void>)]) {
      try {
        listener(...args);
      } catch (error) {
        warn(`a listener of ${event} threw`, error);
      }
    }
  }

  setConnection(connection: RoomConnection): void {
    const now = this.#snapshot.connection;
    if (now.state === "closed") return;
    if (now.state === connection.state && sameLinks(now.participants, connection.participants)) return;
    this.#snapshot = { ...this.#snapshot, connection };
    this.#emit("connection", connection);
  }

  setTalking(sessions: ReadonlySet<string>): void {
    if (sameSessions(sessions, this.#snapshot.talking)) return;
    this.#snapshot = { ...this.#snapshot, talking: sessions };
    this.#emit("talking", sessions);
  }

  /** Says how loud the microphone is now. */
  setLevel(rms: number): void {
    if (!this.#closed) this.#emit("level", rms);
  }

  setPlaybackBlocked(blocked: boolean): void {
    if (this.#closed || this.#snapshot.playbackBlocked === blocked) return;
    this.#snapshot = { ...this.#snapshot, playbackBlocked: blocked };
    this.#emit("playbackBlocked", blocked);
  }

  /** Whether the microphone sends now; the snapshot alone says it. */
  setMicrophone(sending: boolean): void {
    if (this.#snapshot.microphone === sending) return;
    this.#snapshot = { ...this.#snapshot, microphone: sending };
  }

  /** The input the microphone is taken from (`""` for the default). */
  setInputDevice(deviceId: string): void {
    if (this.#closed || this.#snapshot.inputDevice === deviceId) return;
    this.#snapshot = { ...this.#snapshot, inputDevice: deviceId };
    this.#emit("inputDevice", deviceId);
  }

  #setQuality(quality: ConnectionQuality): void {
    if (this.#closed) return;
    this.#snapshot = { ...this.#snapshot, quality };
    this.#emit("quality", quality);
  }

  /** Plays `stream` on `audio`, saying when the browser blocks it. */
  play(audio: { play: (stream: MediaStream) => Promise<void> }, stream: MediaStream): void {
    audio.play(stream).catch((error: unknown) => {
      if (isAutoplayBlock(error)) this.setPlaybackBlocked(true);
      else warn("could not play the audio", error);
    });
  }

  /** Resumes what `resume` plays again, and says the audio plays once it did. */
  async resume(resume: () => Promise<void>): Promise<void> {
    await resume();
    this.setPlaybackBlocked(false);
  }

  /** Samples the quality of what `reports` gives every `interval` ms, until the session closes. */
  sampleQuality(
    reports: () => Promise<readonly (readonly [string, RTCStatsReport])[]>,
    interval: number = defaultQualityInterval,
  ): void {
    this.#qualityTimer = setInterval(() => {
      reports().then(
        (taken) => {
          if (taken.length > 0) this.#setQuality(qualityOf(taken, this.#lossCounters));
        },
        (error: unknown) => {
          warn("could not read the statistics", error);
        },
      );
    }, interval);
  }

  async setOutputDevice(deviceId: string): Promise<void> {
    const set = this.environment.setOutputDevice;
    if (set === undefined) throw new Error("rtc: the output device cannot be chosen here");
    await set(deviceId);
  }

  /** Says the terminal failure; the session closes itself after it. */
  fail(failure: RoomSessionFailure): void {
    if (this.#closed) return;
    this.#snapshot = { ...this.#snapshot, failure };
    this.#emit("failed", failure);
  }

  /** Ends the snapshot as closed, stops the sampling and releases the environment. Idempotent. */
  close(): void {
    if (this.#closed) return;
    this.#closed = true;
    clearInterval(this.#qualityTimer);
    this.setTalking(new Set());
    this.setMicrophone(false);
    this.setConnection({ state: "closed", participants: [] });
    try {
      this.environment.close?.();
    } catch (error) {
      warn("could not release the environment", error);
    }
  }
}

/** The deviceId of `track`, where the browser says it. */
function deviceOf(track: MediaStreamTrack): string | undefined {
  return typeof track.getSettings === "function" ? track.getSettings().deviceId : undefined;
}

/** Whether `error` is the browser's answer to a device it does not have (any more). */
function isMissingDevice(error: unknown): boolean {
  return error instanceof DOMException && (error.name === "OverconstrainedError" || error.name === "NotFoundError");
}

/**
 * The microphone of a session: taken from the environment from the chosen input (`""` for the default), and taken
 * again when its track ends, its device is no longer among the inputs, or another input is chosen. `onReplaced` puts
 * the new track where the old one was sent; `onDevice` hears the choice change, also when the chosen input went away
 * and the microphone went back to the default. What changes the microphone runs one after another.
 */
export class Microphone {
  readonly #environment: RoomEnvironment;
  readonly #onReplaced: (track: MediaStreamTrack, stream: MediaStream) => Promise<void> | void;
  readonly #onDevice: (deviceId: string) => void;
  #stream: MediaStream | null = null;
  #device = "";
  #processing: MicrophoneProcessing = fullProcessing;
  #changes: Promise<void> = Promise.resolve();
  /** The recovery queued and not yet started, which a later call joins. */
  #recovering: Promise<void> | null = null;

  constructor(
    environment: RoomEnvironment,
    onReplaced: (track: MediaStreamTrack, stream: MediaStream) => Promise<void> | void,
    onDevice: (deviceId: string) => void = () => undefined,
  ) {
    this.#environment = environment;
    this.#onReplaced = onReplaced;
    this.#onDevice = onDevice;
  }

  /** The stream held now; read again after an await. */
  get stream(): MediaStream | null {
    return this.#stream;
  }

  track(): MediaStreamTrack | null {
    return this.#stream?.getAudioTracks()[0] ?? null;
  }

  #serial<T>(task: () => Promise<T>): Promise<T> {
    const run = this.#changes.then(task);
    this.#changes = run.then(
      () => undefined,
      () => undefined,
    );
    return run;
  }

  #setDevice(deviceId: string): void {
    if (this.#device === deviceId) return;
    this.#device = deviceId;
    this.#onDevice(deviceId);
  }

  /** Whether the chosen input is gone from the inputs the environment lists (never where it lists none). */
  async #chosenGone(): Promise<boolean> {
    if (this.#device === "") return false;
    const inputs = await this.#environment.audioInputs?.();
    return inputs !== undefined && !inputs.includes(this.#device);
  }

  /** Takes a stream from the chosen input, or from the default once the chosen one is gone. */
  async #take(): Promise<MediaStream> {
    if (await this.#chosenGone()) this.#setDevice("");
    try {
      return await this.#environment.getMicrophone(this.#device, this.#processing);
    } catch (error) {
      if (this.#device === "" || !isMissingDevice(error)) throw error;
      this.#setDevice("");
      return this.#environment.getMicrophone("", this.#processing);
    }
  }

  /** Takes the microphone; null when `keep()` said no more by the time the browser gave it (its tracks stopped). */
  acquire(keep: () => boolean): Promise<MediaStream | null> {
    return this.#serial(async () => {
      if (this.#stream !== null) return this.#stream;
      const stream = await this.#take();
      // Another request took it while the browser asked, or the session no longer wants it.
      const held = this.stream;
      if (!keep() || held !== null) {
        for (const track of stream.getTracks()) track.stop();
        return held;
      }
      this.#hold(stream);
      return stream;
    });
  }

  #hold(stream: MediaStream): void {
    this.#stream = stream;
    const track = stream.getAudioTracks()[0];
    if (track !== undefined)
      track.onended = () => {
        if (this.#stream === stream) void this.recover();
      };
  }

  /** Sends `stream` in place of `held`, which stops. */
  async #replace(held: MediaStream, stream: MediaStream): Promise<void> {
    const next = stream.getAudioTracks()[0];
    if (next === undefined) return;
    next.enabled = held.getAudioTracks()[0]?.enabled ?? true;
    this.#hold(stream);
    try {
      await this.#onReplaced(next, stream);
    } catch (error) {
      warn("could not send the new microphone", error);
    }
    for (const t of held.getTracks()) t.stop();
  }

  setEnabled(enabled: boolean): void {
    for (const track of this.#stream?.getAudioTracks() ?? []) track.enabled = enabled;
  }

  /**
   * Takes the microphone from the input `deviceId` (`""` for the default) now if it holds one, else when it takes it.
   * It rejects, keeping the input in use and the choice, when the browser does not give that input.
   */
  choose(deviceId: string): Promise<void> {
    return this.#serial(async () => {
      const held = this.#stream;
      if (held === null || deviceId === this.#device) {
        this.#setDevice(deviceId);
        return;
      }
      const stream = await this.#environment.getMicrophone(deviceId, this.#processing);
      this.#setDevice(deviceId);
      await this.#swap(held, stream);
    });
  }

  /**
   * Takes the microphone with `processing` now if it holds one, else when it takes it. It rejects, keeping the
   * microphone in use and its processing, when the browser does not give it.
   */
  process(processing: MicrophoneProcessing): Promise<void> {
    return this.#serial(async () => {
      const held = this.#stream;
      if (held === null) {
        this.#processing = processing;
        return;
      }
      const stream = await this.#environment.getMicrophone(this.#device, processing);
      this.#processing = processing;
      await this.#swap(held, stream);
    });
  }

  /** Sends `stream`, just taken, in place of `held`, unless the microphone stopped while the browser asked. */
  async #swap(held: MediaStream, stream: MediaStream): Promise<void> {
    if (this.#stream === held) await this.#replace(held, stream);
    // What was chosen applies when the microphone is taken again.
    else for (const t of stream.getTracks()) t.stop();
  }

  /**
   * Takes the microphone again when its track ended or its device went away (`devicechange`), and goes back to the
   * default when the chosen input is gone, also while it holds no microphone.
   */
  recover(): Promise<void> {
    this.#recovering ??= this.#serial(async () => {
      this.#recovering = null;
      await this.#recover();
    });
    return this.#recovering;
  }

  async #recover(): Promise<void> {
    const held = this.#stream;
    const track = held?.getAudioTracks()[0];
    if (held === null || track === undefined) {
      if (await this.#chosenGone()) this.#setDevice("");
      return;
    }
    if (track.readyState !== "ended") {
      const device = deviceOf(track);
      const inputs = await this.#environment.audioInputs?.();
      if (device === undefined || inputs === undefined || inputs.includes(device)) return;
    }
    let stream: MediaStream;
    try {
      stream = await this.#take();
    } catch (error) {
      warn("could not take the microphone again", error);
      return;
    }
    await this.#swap(held, stream);
  }

  stop(): void {
    for (const track of this.#stream?.getTracks() ?? []) {
      track.onended = null;
      track.stop();
    }
    this.#stream = null;
  }
}
