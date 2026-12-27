// SPDX-License-Identifier: AGPL-3.0-only

// The app's two built-in sounds, synthesized with Web Audio as they play, so that the app ships no recording: the
// notifications' (ADR-0086 §12), a short, soft chime of two rising notes, and that of a hand raised in a voice chat room
// (ADR-0100 §5), two lower notes that fall, shorter and softer still, since it sounds over people who talk. A browser lets a page sound only once its reader acted on it: a press
// (`trySound`) starts the page's audio, after which `playSound` sounds without one; in a page that may not sound, and
// in a browser without Web Audio, both play nothing and say so. Of the tabs of one browser a single one sounds at a
// time (Web Locks, where the browser has them), so that what every tab hears of the stream is one sound. Both play on
// the device alone, through audio contexts of their own: nothing of them reaches the microphone's track of a call.

/** A sound: its notes, the shares of a note's own pitch and of those over it, how quick it comes and how long it is. */
type Sound = {
  readonly notes: readonly { readonly frequency: number; readonly start: number; readonly gain: number }[];
  readonly partials: readonly { readonly multiple: number; readonly share: number }[];
  readonly attackSeconds: number;
  readonly seconds: number;
  /** The lock one tab holds while it sounds: a sound's own, so that one sound silences no other. */
  readonly lock: string;
};

/** The chime: A5, then E6 a moment later, each a sine with a little of its octave, a quick attack and a decay. */
const chime: Sound = {
  notes: [
    { frequency: 880, start: 0, gain: 0.32 },
    { frequency: 1318.51, start: 0.09, gain: 0.26 },
  ],
  partials: [
    { multiple: 1, share: 1 },
    { multiple: 2, share: 0.15 },
  ],
  attackSeconds: 0.005,
  seconds: 0.5,
  lock: "my:sound",
};

/** The raised hand: C5, then G4, with a trace of the twelfth over each, as of wood, at about half the chime's level. */
const hand: Sound = {
  notes: [
    { frequency: 523.25, start: 0, gain: 0.16 },
    { frequency: 392, start: 0.11, gain: 0.14 },
  ],
  partials: [
    { multiple: 1, share: 1 },
    { multiple: 3, share: 0.06 },
  ],
  attackSeconds: 0.012,
  seconds: 0.36,
  lock: "my:hand-sound",
};
/** How long a page that may not sound yet is given to start its audio. */
const startMs = 150;

type AudioGlobals = { AudioContext?: typeof AudioContext; webkitAudioContext?: typeof AudioContext };

/**
 * The page's audio contexts, each made on first use: a browser that let one run once lets it run again. One plays on
 * the device's default output (`""`), and another on each output a sound was asked to play on.
 */
const contexts = new Map<string, AudioContext>();
/** When a context plays on the output it was made for: nothing of a sound is to come out of another before. */
const placed = new WeakMap<AudioContext, Promise<void>>();

/** An AudioContext that may choose its output (Chrome and Edge 110 and later). */
type SinkContext = AudioContext & { setSinkId?: (sinkId: string) => Promise<void> };

function pageAudio(output = ""): AudioContext | undefined {
  const made = contexts.get(output);
  if (made !== undefined) return made;
  const globals = globalThis as AudioGlobals;
  const Context = globals.AudioContext ?? globals.webkitAudioContext;
  if (Context === undefined) return undefined;
  let context: SinkContext;
  try {
    context = new Context();
  } catch {
    return undefined;
  }
  contexts.set(output, context);
  // An output that is gone, or that the browser does not let the page choose: the default plays.
  if (output !== "") placed.set(context, context.setSinkId?.(output).catch(() => undefined) ?? Promise.resolve());
  return context;
}

const wait = (ms: number) => new Promise<void>((done) => setTimeout(done, ms));

/** Whether `audio` runs, starting it where the browser lets the page; a page that may not sound stays silent. */
async function running(audio: AudioContext, ms: number): Promise<boolean> {
  const runs = () => audio.state === "running";
  if (runs()) return true;
  // Where the page may not sound, the browser leaves this pending, or refuses it.
  await Promise.race([audio.resume().catch(() => undefined), wait(ms)]);
  return runs();
}

/** Schedules `sound` on `audio`, from now. */
function schedule(audio: AudioContext, sound: Sound): void {
  const now = audio.currentTime;
  const end = now + sound.seconds;
  for (const note of sound.notes) {
    const at = now + note.start;
    const level = audio.createGain();
    level.gain.setValueAtTime(0, at);
    level.gain.linearRampToValueAtTime(note.gain, at + sound.attackSeconds);
    // Down to silence by the end, so that stopping does not click.
    level.gain.exponentialRampToValueAtTime(0.001, end);
    level.connect(audio.destination);
    for (const partial of sound.partials) {
      const tone = audio.createOscillator();
      tone.type = "sine";
      tone.frequency.value = note.frequency * partial.multiple;
      const part = audio.createGain();
      part.gain.value = partial.share;
      tone.connect(part);
      part.connect(level);
      tone.start(at);
      tone.stop(end);
    }
  }
}

/**
 * Plays `sound` for something that arrived, with no press of the reader's: once in the browser, whichever of its tabs
 * is first, and only where the page may sound. It resolves to whether this tab played it.
 */
async function playOnce(sound: Sound, output?: string): Promise<boolean> {
  const audio = pageAudio(output);
  if (audio === undefined) return false;
  await placed.get(audio);
  if (!(await running(audio, startMs))) return false;
  const locks = typeof navigator === "undefined" ? undefined : (navigator.locks as LockManager | undefined);
  if (locks === undefined) {
    schedule(audio, sound);
    return true;
  }
  try {
    return await locks.request(sound.lock, { ifAvailable: true }, async (lock): Promise<boolean> => {
      if (lock === null) return false;
      schedule(audio, sound);
      await wait(sound.seconds * 1000);
      return true;
    });
  } catch {
    // The browser refused the lock (a document without storage access): this tab sounds by itself.
    schedule(audio, sound);
    return true;
  }
}

/** Plays the notifications' sound for one that arrived, once in the browser; resolves to whether this tab played it. */
export const playSound = (): Promise<boolean> => playOnce(chime);

/**
 * Plays the sound of a raised hand, once in the browser, on the output `output` of the call (`""` for the device's
 * default), so that who hears the room in headphones hears it there; resolves to whether this tab played it.
 */
export const playHandSound = (output = ""): Promise<boolean> => playOnce(hand, output);

/**
 * Plays the notifications' sound as the reader pressed for it, which lets the page sound from then on. It resolves to whether it
 * played: not in a browser without Web Audio, or one that keeps the page silent even so.
 */
export async function trySound(): Promise<boolean> {
  const audio = pageAudio();
  if (audio === undefined || !(await running(audio, 1000))) return false;
  schedule(audio, chime);
  return true;
}
