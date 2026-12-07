// SPDX-License-Identifier: AGPL-3.0-only
// The signals of one P2P pair within the server's rate limit (ADR-0101 §4): the candidates gathered together go in one
// signal of `candidates`, split at the server's limits of entries and bytes and sent before any other signal of the
// pair; a signal refused for too many (SignalThrottled) is sent again after its wait, ahead of the signals after it;
// and the candidates received, in either form, are each added in order. The session's signaling port is played by the
// test, which answers each send as the server would.
import { afterEach, beforeEach, describe, expect, jest, spyOn, test } from "bun:test";
import {
  candidateWait,
  createRoomSession,
  maxSignalBytes,
  maxSignalCandidates,
  maxSignalWait,
  SignalThrottled,
  type OutgoingSignal,
  type RoomGrant,
} from "./index";
import { FakePeerConnection, fakeEnvironment, resetFakes, settle } from "./test/fake";

const grant: RoomGrant = {
  kind: "p2p",
  iceServers: [{ urls: ["stun:stun.example"] }],
  relayOnly: false,
  expiresAt: Date.parse("2026-10-26T18:00:00Z"),
};

/** A description of the other side, under the ICE username fragment `ufrag`. */
const description = (ufrag: string) =>
  `v=0\r\na=ice-ufrag:${ufrag}\r\nm=audio 9 UDP/TLS/RTP/SAVPF 111\r\na=sendrecv\r\n`;

/** The candidate numbered `n`, with `padding` after it. */
function candidate(n: number, padding = ""): RTCIceCandidateInit & { candidate: string } {
  return {
    candidate: `candidate:${String(n)} 1 udp 1 192.0.2.${String(n % 250)} 9 typ host${padding}`,
    sdpMid: "0",
    sdpMLineIndex: 0,
  };
}

/** The `candidate` lines of the JSON entries of `signals`, in order. */
function lines(signals: readonly OutgoingSignal[]): string[] {
  return signals.flatMap((s) =>
    [...(s.candidates ?? [])].map((entry) => (JSON.parse(entry) as RTCIceCandidateInit).candidate ?? ""),
  );
}

const bytes = (text: string) => new TextEncoder().encode(text).length;

/**
 * One session (`self`) in a room with one other (`peer`), both speakers: every send of the session is kept, in order,
 * and answered as `answer` says (resolved by default).
 */
function pair(self = "s2", peer = "s1") {
  const pcs: FakePeerConnection[] = [];
  /** Every signal the session tried to send, in order. */
  const attempts: OutgoingSignal[] = [];
  /** The signals the server took, in order. */
  const sent: OutgoingSignal[] = [];
  let answer: (signal: OutgoingSignal, attempt: number) => Error | null = () => null;
  const session = createRoomSession({
    session: self,
    grant,
    environment: fakeEnvironment({
      createPeerConnection: (configuration) => {
        const pc = new FakePeerConnection(configuration);
        pcs.push(pc);
        return pc as unknown as RTCPeerConnection;
      },
    }),
    signaling: {
      send: (signal) => {
        attempts.push(signal);
        const error = answer(signal, attempts.length);
        if (error !== null) return Promise.reject(error);
        sent.push(signal);
        return Promise.resolve();
      },
    },
  });
  const pc = () => {
    const made = pcs[0];
    if (made === undefined) throw new Error("no connection was made");
    return made;
  };
  return {
    session,
    attempts,
    sent,
    pc,
    /** Answers the sends from now on as `with` says: an error to reject with, or null to take it. */
    answer: (with_: (signal: OutgoingSignal, attempt: number) => Error | null) => {
      answer = with_;
    },
    /** The roster: the peer is in the room, and both speak. */
    connect: () => {
      session.update({ speaker: true, members: [{ session: peer, speaker: true }] });
    },
    /** The browser gathers `inits`, one after another. */
    gather: (...inits: RTCIceCandidateInit[]) => {
      for (const init of inits) pc().onicecandidate?.({ candidate: { toJSON: () => init } });
    },
    /** The browser has gathered every candidate. */
    endGathering: () => {
      pc().onicecandidate?.({ candidate: null });
    },
    /** The candidate signals among `signals`. */
    candidates: (signals: readonly OutgoingSignal[] = sent) => signals.filter((s) => s.kind === "candidate"),
    /** The peer's answer to the session's offer. */
    answered: () => {
      session.receiveSignal({ from: peer, kind: "answer", sdp: description("r1") });
    },
  };
}

/** Moves the fake clock on by `ms` and lets what it started run. */
async function advance(ms: number): Promise<void> {
  jest.advanceTimersByTime(ms);
  await settle();
}

/** A session that sent its offer, and the candidates its browser gathered with it. */
async function offered() {
  const p = pair();
  p.connect();
  await settle();
  await advance(candidateWait);
  expect(p.sent.filter((s) => s.kind === "offer")).toHaveLength(1);
  return p;
}

/** A session whose offer was answered, and whose first candidates went out: what follows is the test's. */
async function negotiated() {
  const p = await offered();
  p.answered();
  await settle();
  expect(p.pc().signalingState).toBe("stable");
  return p;
}

beforeEach(() => {
  resetFakes();
  jest.useFakeTimers();
});

afterEach(() => {
  jest.useRealTimers();
});

describe("the candidates gathered together go in one signal", () => {
  test("waits candidateWait from the first, and sends even one as `candidates`", async () => {
    const p = await offered();
    const before = p.sent.length;
    p.gather(candidate(100));
    await advance(candidateWait - 1);
    expect(p.sent.slice(before)).toEqual([]);
    await advance(1);
    const batches = p.candidates(p.sent.slice(before));
    expect(batches).toHaveLength(1);
    expect(batches[0]?.to).toBe("s1");
    expect(batches[0]?.candidate).toBeUndefined();
    expect(lines(batches)).toEqual([candidate(100).candidate]);
  });

  test(`40 candidates go as ${String(maxSignalCandidates)} and 8, in their order`, async () => {
    const p = await offered();
    const before = p.sent.length;
    const ours = Array.from({ length: 40 }, (_, i) => candidate(100 + i));
    p.gather(...ours);
    await advance(candidateWait);

    expect(maxSignalCandidates).toBe(32);
    const batches = p.candidates(p.sent.slice(before));
    expect(batches.map((s) => s.candidates?.length)).toEqual([32, 8]);
    expect(lines(batches)).toEqual(ours.map((c) => c.candidate));
  });

  test(`a batch stays within ${String(maxSignalBytes)} bytes of UTF-8, counted as the server does`, async () => {
    const p = await offered();
    const before = p.sent.length;
    // Each about 950 bytes of UTF-8 in about 350 characters: 20 of them pass the limit in bytes, not in characters.
    const wide = Array.from({ length: 20 }, (_, i) => candidate(100 + i, ` ${"あ".repeat(300)}`));
    p.gather(...wide);
    await advance(candidateWait);

    const batches = p.candidates(p.sent.slice(before));
    expect(batches.length).toBeGreaterThan(1);
    for (const batch of batches) {
      const entries = batch.candidates ?? [];
      expect(entries.reduce((sum, entry) => sum + bytes(entry), 0)).toBeLessThanOrEqual(maxSignalBytes);
      expect(entries.length).toBeLessThanOrEqual(maxSignalCandidates);
    }
    expect(lines(batches)).toEqual(wide.map((c) => c.candidate));
  });

  test("the candidates waiting go in one batch before an offer of the pair", async () => {
    const p = await negotiated();
    const before = p.sent.length;
    p.gather(candidate(100), candidate(101), candidate(102));
    // ICE fails: the session restarts it, which makes an offer at once.
    p.pc().setIce("failed");
    await settle();

    const after = p.sent.slice(before);
    expect(after.map((s) => s.kind)).toEqual(["candidate", "offer"]);
    expect(lines(after).slice(0, 3)).toEqual([100, 101, 102].map((n) => candidate(n).candidate));
  });

  test("a candidate of an offer's own ICE generation goes after that offer, which the other side needs first", async () => {
    const p = await negotiated();
    const before = p.sent.length;
    p.gather(candidate(100));
    // ICE fails: the restart's offer has new credentials, and the browser gathers a candidate of them at once.
    p.pc().setIce("failed");
    await settle();
    await advance(candidateWait);

    const after = p.sent.slice(before);
    const offer = after.find((s) => s.kind === "offer");
    const fragment = /^a=ice-ufrag:(\S+)/mu.exec(offer?.sdp ?? "")?.[1];
    expect(after.map((s) => s.kind)).toEqual(["candidate", "offer", "candidate"]);
    expect(lines(after.slice(0, 1))).toEqual([candidate(100).candidate]);
    const own = (after[2]?.candidates ?? []).map(
      (entry) => (JSON.parse(entry) as RTCIceCandidateInit).usernameFragment,
    );
    expect(own.length).toBeGreaterThan(0);
    expect(own.every((f) => f === fragment)).toBe(true);
  });

  test("goes at once when the gathering ends, and nothing more after the wait", async () => {
    const p = await offered();
    const before = p.sent.length;
    p.gather(candidate(100), candidate(101));
    p.endGathering();
    await settle();

    expect(p.sent.slice(before).map((s) => s.kind)).toEqual(["candidate"]);
    expect(lines(p.sent.slice(before))).toEqual([candidate(100).candidate, candidate(101).candidate]);
    await advance(candidateWait);
    expect(p.sent.slice(before)).toHaveLength(1);
  });

  test("the batch waiting is dropped when the session or the pair closes", async () => {
    const closing = await offered();
    const triedBeforeClose = closing.attempts.length;
    closing.gather(candidate(100));
    closing.session.close();
    await advance(candidateWait);
    expect(closing.attempts.slice(triedBeforeClose)).toEqual([]);

    const leaving = await offered();
    const triedBeforeLeave = leaving.attempts.length;
    leaving.gather(candidate(100));
    leaving.session.update({ speaker: true, members: [] });
    await settle();
    expect(leaving.pc().closed).toBe(true);
    await advance(candidateWait);
    expect(leaving.candidates(leaving.attempts.slice(triedBeforeLeave))).toEqual([]);
  });
});

describe("a signal refused for too many is sent again after its wait", () => {
  test("a throttled candidate batch goes again after the wait, and still before the offer after it", async () => {
    const p = await negotiated();
    const before = p.sent.length;
    const tried = p.attempts.length;
    let throttled = 0;
    p.answer((signal) => {
      if (signal.kind !== "candidate" || throttled > 0) return null;
      throttled++;
      return new SignalThrottled(2_000);
    });
    p.gather(candidate(100), candidate(101));
    await advance(candidateWait);
    expect(throttled).toBe(1);
    p.pc().setIce("failed");
    await settle();

    await advance(2_000 - 1);
    expect(p.sent.slice(before)).toEqual([]);
    expect(p.attempts.slice(tried).map((s) => s.kind)).toEqual(["candidate"]);

    await advance(1);
    const after = p.sent.slice(before);
    expect(after[0]?.kind).toBe("candidate");
    expect(lines(after.slice(0, 1))).toEqual([candidate(100).candidate, candidate(101).candidate]);
    expect(after.map((s) => s.kind)).toContain("offer");
  });

  test("a throttled offer goes again, the same, before the candidates gathered after it", async () => {
    const p = pair();
    p.answer((signal) =>
      signal.kind === "offer" && p.attempts.filter((s) => s.kind === "offer").length === 1
        ? new SignalThrottled(1_000)
        : null,
    );
    p.connect();
    await settle();
    expect(p.attempts.map((s) => s.kind).at(-1)).toBe("offer");
    const tried = p.attempts.length;
    p.gather(candidate(100));
    await advance(candidateWait);
    expect(p.attempts.slice(tried)).toEqual([]);

    await advance(1_000 - candidateWait);
    const kinds = p.sent.map((s) => s.kind);
    expect(kinds.indexOf("offer")).toBeLessThan(kinds.lastIndexOf("candidate"));
    expect(lines(p.sent.slice(kinds.indexOf("offer"))).at(-1)).toBe(candidate(100).candidate);
    expect(p.sent.find((s) => s.kind === "offer")?.sdp).toBe(p.attempts.find((s) => s.kind === "offer")?.sdp);
  });

  test(`waits at most maxSignalWait (${String(maxSignalWait)} ms), and tries until it is sent`, async () => {
    const p = await negotiated();
    let throttled = 0;
    p.answer((signal) => {
      if (signal.kind !== "candidate" || throttled >= 2) return null;
      throttled++;
      return new SignalThrottled(60_000);
    });
    p.gather(candidate(100));
    await advance(candidateWait);
    const tries = () => p.candidates(p.attempts).length;
    expect(tries()).toBe(2);

    await advance(maxSignalWait - 1);
    expect(tries()).toBe(2);
    await advance(1);
    expect(tries()).toBe(3);
    await advance(maxSignalWait);
    expect(tries()).toBe(4);
    expect(p.candidates()).toHaveLength(2);
    await advance(maxSignalWait);
    expect(tries()).toBe(4);
  });

  test("closing the session or the pair ends the wait", async () => {
    const closing = await negotiated();
    closing.answer((signal) => (signal.kind === "candidate" ? new SignalThrottled(1_000) : null));
    closing.gather(candidate(100));
    await advance(candidateWait);
    const tried = closing.attempts.length;
    closing.session.close();
    await advance(maxSignalWait * 2);
    expect(closing.attempts).toHaveLength(tried);

    resetFakes();
    const leaving = await negotiated();
    leaving.answer((signal) => (signal.kind === "candidate" ? new SignalThrottled(1_000) : null));
    leaving.gather(candidate(100));
    await advance(candidateWait);
    const triedBefore = leaving.attempts.length;
    leaving.session.update({ speaker: true, members: [] });
    await settle();
    await advance(maxSignalWait * 2);
    expect(leaving.attempts).toHaveLength(triedBefore);
  });

  test("a candidate batch refused otherwise is warned about and not sent again", async () => {
    const warn = spyOn(console, "warn").mockImplementation(() => undefined);
    try {
      const p = await negotiated();
      p.answer((signal) => (signal.kind === "candidate" ? new Error("422") : null));
      p.gather(candidate(100));
      await advance(candidateWait);
      const tried = p.candidates(p.attempts).length;
      await advance(maxSignalWait * 2);
      expect(p.candidates(p.attempts)).toHaveLength(tried);
      expect(warn).toHaveBeenCalled();
    } finally {
      warn.mockRestore();
    }
  });
});

describe("the candidates received", () => {
  /** The JSON of a candidate of the peer's description `r1`. */
  const remote = (n: number) => JSON.stringify({ ...candidate(n), usernameFragment: "r1" });

  test("`candidates` are added each in order, before and after the remote description, as a single `candidate` is", async () => {
    jest.useRealTimers();
    const p = pair("s1", "s2");
    p.connect();
    await settle();
    p.session.receiveSignal({ from: "s2", kind: "candidate", candidates: [remote(1), remote(2)] });
    p.session.receiveSignal({ from: "s2", kind: "offer", sdp: description("r1") });
    p.session.receiveSignal({ from: "s2", kind: "candidate", candidates: [remote(3), remote(4)] });
    p.session.receiveSignal({ from: "s2", kind: "candidate", candidate: remote(5) });
    await settle();

    expect(p.pc().candidates.map((c) => c.candidate)).toEqual([1, 2, 3, 4, 5].map((n) => candidate(n).candidate));
    expect(p.sent.filter((s) => s.kind === "answer")).toHaveLength(1);
  });

  test("an entry that is not JSON is warned about and skipped, and the others are added", async () => {
    jest.useRealTimers();
    const warn = spyOn(console, "warn").mockImplementation(() => undefined);
    try {
      const p = pair("s1", "s2");
      p.connect();
      await settle();
      p.session.receiveSignal({ from: "s2", kind: "offer", sdp: description("r1") });
      p.session.receiveSignal({ from: "s2", kind: "candidate", candidates: [remote(1), "{not json", remote(2)] });
      await settle();

      expect(p.pc().candidates.map((c) => c.candidate)).toEqual([1, 2].map((n) => candidate(n).candidate));
      expect(warn).toHaveBeenCalled();
    } finally {
      warn.mockRestore();
    }
  });
});
