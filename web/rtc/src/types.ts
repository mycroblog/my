// SPDX-License-Identifier: AGPL-3.0-only
// The boundary of the audio of a call (ADR-0101 §7): one RoomSession per joined session of a room, whatever carries
// its audio (P2P or the media nodes' SFU on the web; a native implementation behind the same interface later). It knows nothing of mycroblog: its caller hands it the grant, the roster of each room state, the signals of
// P2P and, for the SFU, a way to get a new grant, and hears what it does through its events. It holds no React and no
// DOM subtree, so a session outlives every screen.

/** What carries the audio of a room (ADR-0101 §1). */
export type RoomKind = "p2p" | "sfu";

/** A STUN or TURN server, as the grant names it (the browser's RTCIceServer). */
export type IceServer = {
  readonly urls: readonly string[];
  readonly username?: string | undefined;
  readonly credential?: string | undefined;
};

/** What a session needs to connect to the audio of a room (ADR-0101 §2 `Grant`). */
export type RoomGrant = {
  /** What carries the audio: `p2p` or `sfu`; any other is refused by `createRoomSession`. */
  readonly kind: string;
  /** The `wss:` URL of the media node that holds the room (`sfu`); absent for P2P. */
  readonly url?: string | undefined;
  /** The media node's ticket (`sfu`), which connects once within 30 seconds; absent for P2P. */
  readonly token?: string | undefined;
  readonly iceServers: readonly IceServer[];
  /** Whether the connections go through TURN only (`iceTransportPolicy: "relay"`, ADR-0101 §5). */
  readonly relayOnly: boolean;
  /** When the grant expires, in milliseconds since the epoch: the caller renews it before then. */
  readonly expiresAt: number;
};

/** Another live session of the room, as the latest room state has it. */
export type RoomMember = {
  readonly session: string;
  /** Whether the participant may speak: only a speaker's audio is played (ADR-0101 §4). */
  readonly speaker: boolean;
  /**
   * The ID the media node of `sfu` names the participant by in its offers and its `speaking` (an account ID); without
   * it, `sfu` neither plays nor shows as talking what the node says of the participant.
   */
  readonly participant?: string | undefined;
};

/** The room as the latest room state has it: whether this session speaks, and the other live sessions. */
export type RoomRoster = { readonly speaker: boolean; readonly members: readonly RoomMember[] };

/** A signal of P2P (ADR-0101 §4). */
export type SignalKind = "offer" | "answer" | "candidate" | "restart";

/**
 * `sdp` of an offer or an answer; of a candidate, either `candidate` (the JSON of an RTCIceCandidateInit) or
 * `candidates` (up to 32 of them gathered together, in order). A session sends `candidates`, and takes both.
 */
export type Signal = {
  readonly kind: SignalKind;
  readonly sdp?: string | undefined;
  readonly candidate?: string | undefined;
  readonly candidates?: readonly string[] | undefined;
};

/** A signal this session sends to another. */
export type OutgoingSignal = Signal & { readonly to: string };

/** A signal another session sent to this one. */
export type IncomingSignal = Signal & { readonly from: string };

/**
 * How P2P reaches the other sessions: `send` carries a signal out (the caller posts it to the server), and the caller
 * feeds each signal that comes in to `RoomSession.receiveSignal`. A send that rejects with SignalThrottled is sent
 * again after its wait, before the signals after it; a description that fails otherwise is negotiated again.
 */
export type SignalingPort = { readonly send: (signal: OutgoingSignal) => Promise<void> };

/** The refusal of a signal because the session sent too many (the server's 429): send it again after `waitMs`. */
export class SignalThrottled extends Error {
  override name = "SignalThrottled";
  readonly waitMs: number;

  constructor(waitMs: number, cause?: unknown) {
    super(`rtc: too many signals, wait ${waitMs} ms`, cause === undefined ? undefined : { cause });
    this.waitMs = waitMs;
  }
}

/**
 * How the media path stands: `connecting` until it is up, `connected`, `reconnecting` while it recovers by itself (an
 * ICE restart), `lost` when it went away and needs a new grant (`reconnect`), and
 * `closed` once the session closed or failed.
 */
export type ConnectionState = "connecting" | "connected" | "reconnecting" | "lost" | "closed";

/** The media path to one other session: P2P has one per pair, an SFU one per participant it reports. */
export type ParticipantLink = {
  readonly session: string;
  readonly state: "connecting" | "connected" | "reconnecting";
};

/** The connection of the session, and of each participant it reaches. */
export type RoomConnection = { readonly state: ConnectionState; readonly participants: readonly ParticipantLink[] };

/**
 * The quality of the media path from WebRTC's statistics, sampled periodically (ADR-0101 §7): the round-trip time
 * and the jitter in milliseconds, and the fraction of the packets lost since the previous sample (0–1); null where
 * the statistics do not say.
 */
export type ConnectionQuality = {
  readonly rtt: number | null;
  readonly jitter: number | null;
  readonly packetLoss: number | null;
};

/**
 * Why a session ended by itself: `unavailable` when what carries the audio cannot run (the media node speaks another
 * version). The session is closed after it.
 */
export type RoomFailureReason = "unavailable";

/** The terminal failure of a session. */
export class RoomSessionFailure extends Error {
  override name = "RoomSessionFailure";
  readonly reason: RoomFailureReason;

  constructor(reason: RoomFailureReason, cause?: unknown) {
    super(`rtc: the session ended: ${reason}`, cause === undefined ? undefined : { cause });
    this.reason = reason;
  }
}

/** What a session tells its caller; each listener hears only changes, but for `level`. */
export type RoomSessionEvents = {
  connection: (connection: RoomConnection) => void;
  /** The sessions talking now, this session's own among them while its microphone sends. */
  talking: (sessions: ReadonlySet<string>) => void;
  /**
   * How loud this session's microphone is, every `talkingSample` ms while it sends and the environment can measure it:
   * the RMS that tells who is talking, 0–1; and 0 once it sends no more. A reading, not a change: `snapshot` leaves it
   * out.
   */
  level: (rms: number) => void;
  /** True when the browser did not let the audio play (`resumePlayback` from a gesture), false once it plays. */
  playbackBlocked: (blocked: boolean) => void;
  /** The input the microphone is taken from changed (`""` for the default): chosen, or gone back to the default. */
  inputDevice: (deviceId: string) => void;
  quality: (quality: ConnectionQuality) => void;
  failed: (failure: RoomSessionFailure) => void;
};

/** Everything the events but `level` have said, as one value that changes identity only when something changed. */
export type RoomSessionSnapshot = {
  readonly connection: RoomConnection;
  readonly talking: ReadonlySet<string>;
  readonly playbackBlocked: boolean;
  /** Whether the microphone sends: it is on and the session speaks. */
  readonly microphone: boolean;
  /** The input the microphone is taken from, or will be when it is taken (`""` for the default). */
  readonly inputDevice: string;
  readonly quality: ConnectionQuality | null;
  readonly failure: RoomSessionFailure | null;
};

/** What a session can do where it runs. */
export type RoomSessionCapabilities = {
  /** Whether `setOutputDevice` can choose where the audio plays (setSinkId). */
  readonly outputSelection: boolean;
};

/**
 * The connection of one joined session to the audio of a room. It reconnects by itself (an ICE restart on a failure
 * or a network change) and takes the microphone again when its device goes away; what
 * it cannot recover from alone it says as `lost` (give it a new grant with `reconnect`) or as `failed`.
 */
export interface RoomSession {
  readonly kind: RoomKind;
  /** This session's ID. */
  readonly session: string;
  readonly capabilities: RoomSessionCapabilities;
  /** Takes the roster of the latest room state: whom it connects to, whose audio it plays, whether it may send. */
  update(roster: RoomRoster): void;
  /**
   * Turns the microphone on (asking the browser for it the first time) or off. Turning it on rejects when the browser
   * does not give it, or when the media server does not let the session send in time. Only a speaker sends: call it
   * after `update` made the session a speaker. Calls apply one after another, the latest one last.
   */
  setMicrophone(on: boolean): Promise<void>;
  /**
   * Takes the microphone from the input `deviceId` (`""` for the default): at once, replacing the sent track without a
   * renegotiation, if the session holds it; else when it takes it. It rejects, keeping the input in use, when the
   * browser does not give that input. When the chosen input goes away, the session goes back to the default and says
   * so (`inputDevice`).
   */
  setInputDevice(deviceId: string): Promise<void>;
  /**
   * Takes the microphone with `processing`, all of it on until this is called: at once, replacing the sent track as
   * `setInputDevice` does, if the session holds it; else when it takes it. It rejects, keeping the microphone in use,
   * when the browser does not give it.
   */
  setProcessing(processing: MicrophoneProcessing): Promise<void>;
  /** Plays the audio on the output device `deviceId` (`""` for the default); rejects without `outputSelection`. */
  setOutputDevice(deviceId: string): Promise<void>;
  /**
   * Takes a renewed grant on the live connections (ADR-0101 §5): P2P sets its ICE servers on each connection and
   * restarts ICE with them; `sfu` sets its ICE servers on its connection.
   */
  renew(grant: RoomGrant): void;
  /** Connects again with a new grant, for the same session, after the connection was lost. */
  reconnect(grant: RoomGrant): void;
  /** Takes a signal of P2P from another session; other kinds ignore it. */
  receiveSignal(signal: IncomingSignal): void;
  /** Plays the audio the browser blocked, from the user's gesture; rejects while some stays blocked. */
  resumePlayback(): Promise<void>;
  snapshot(): RoomSessionSnapshot;
  /** Listens to `event` until the function it returns is called. */
  on<E extends keyof RoomSessionEvents>(event: E, listener: RoomSessionEvents[E]): () => void;
  /**
   * Leaves: stops every track, closes every connection, audio and the environment's audio context. Idempotent; the
   * session says nothing after it but its last `talking` (nobody, if anyone talked) and `connection` (closed).
   */
  close(): void;
}

/** What the browser does to the microphone before it is sent (ADR-0101 §7). */
export type MicrophoneProcessing = {
  readonly noiseSuppression: boolean;
  readonly autoGainControl: boolean;
  readonly echoCancellation: boolean;
};

/** Everything on: how a session takes the microphone until `setProcessing` says otherwise. */
export const fullProcessing: MicrophoneProcessing = {
  noiseSuppression: true,
  autoGainControl: true,
  echoCancellation: true,
};

/** The audio of one remote participant. */
export type RemoteAudio = {
  /** Plays `stream`; rejects with a `NotAllowedError` when the browser does not let it play without a gesture. */
  play: (stream: MediaStream) => Promise<void>;
  /** Plays again after the browser blocked it, from the user's gesture; rejects while it stays blocked. */
  resume: () => Promise<void>;
  /** Whether the user hears it. */
  setAudible: (audible: boolean) => void;
  close: () => void;
};

/** The level of the audio of one stream, for telling who is talking. */
export type LevelMeter = {
  /** The level now: the RMS of the latest samples, from 0 (silence) to 1. */
  level: () => number;
  close: () => void;
};

/**
 * What a session takes from where it runs; `browserEnvironment` gives the browser's, and the tests give fakes. A
 * session owns its environment: `close` releases it.
 */
export type RoomEnvironment = {
  createPeerConnection: (configuration: RTCConfiguration) => RTCPeerConnection;
  /**
   * The microphone of the input `deviceId` (`""` for the default), with `processing`, audio only (ADR-0101 §7). It
   * rejects with an `OverconstrainedError` or a `NotFoundError` when the
   * input is not there.
   */
  getMicrophone: (deviceId: string, processing: MicrophoneProcessing) => Promise<MediaStream>;
  /** A stream of `tracks` (a remote track that came without its stream). */
  createStream: (tracks: readonly MediaStreamTrack[]) => MediaStream;
  createRemoteAudio: () => RemoteAudio;
  /** Measures the level of `stream`; absent, or null, where it cannot (then nobody shows as talking). */
  createLevelMeter?: ((stream: MediaStream) => LevelMeter | null) | undefined;
  /** Plays every remote audio on the output device `deviceId`; absent where it cannot. */
  setOutputDevice?: ((deviceId: string) => Promise<void>) | undefined;
  /** The IDs of the audio inputs there are now. */
  audioInputs?: (() => Promise<readonly string[]>) | undefined;
  /** Calls `onChange` when the media devices change, until the function it returns is called. */
  watchDevices?: ((onChange: () => void) => () => void) | undefined;
  /** Calls `onChange` when the network comes back or changes, until the function it returns is called. */
  watchNetwork?: ((onChange: () => void) => () => void) | undefined;
  /** Opens the WebSocket to the media node of `sfu`; by default `new WebSocket(url)`. */
  openSocket?: ((url: string) => WebSocket) | undefined;
  /** Releases what the environment holds (its audio context). */
  close?: (() => void) | undefined;
};

/** What `createRoomSession` takes. */
export type RoomSessionOptions = {
  readonly grant: RoomGrant;
  /** This session's ID: P2P's side of each pair, and the session the ticket of `sfu` names. */
  readonly session: string;
  /** How P2P sends its signals; required for P2P, unused by `sfu`. */
  readonly signaling?: SignalingPort | undefined;
  /**
   * Asks the caller for a new grant of the same session (`POST /voice/rooms/{id}/grant`): `sfu` asks when its node
   * moved the room (`migrate`), refused the ticket, or went away, since each ticket connects once. Rejects when none
   * can be had now; the session then says `lost` and waits for `reconnect`. Unused by P2P; without it,
   * `sfu` says `lost` at once.
   */
  readonly requestGrant?: (() => Promise<RoomGrant>) | undefined;
  readonly environment: RoomEnvironment;
  /** How often the quality is sampled, in milliseconds (5000 by default). */
  readonly qualityInterval?: number | undefined;
};

/** The configuration of an RTCPeerConnection from a grant (ADR-0101 §5). */
export function rtcConfiguration(grant: RoomGrant): RTCConfiguration {
  return {
    iceServers: grant.iceServers.map((server) => ({
      urls: [...server.urls],
      ...(server.username === undefined ? {} : { username: server.username }),
      ...(server.credential === undefined ? {} : { credential: server.credential }),
    })),
    iceTransportPolicy: grant.relayOnly ? "relay" : "all",
  };
}
