// SPDX-License-Identifier: AGPL-3.0-only
// The bitrate of the Opus that a session of P2P sends (ADR-0101 §7): the browser encodes at the `maxaveragebitrate`
// that the description of the other side asks for (RFC 7587 §6.1), and without one at its own default, 32 kbit/s or
// less in Chrome and Safari.

/** What a speaker of P2P sends to each participant, in bit/s: they upload one copy per participant. */
export const p2pBitrate = 64_000;

/** `sdp` asking for Opus at `bitrate` bit/s, or at what it asks for already when that is less. */
export function askBitrate(sdp: string, bitrate: number): string {
  let asked = sdp;
  for (const [rtpmap, type = ""] of sdp.matchAll(/^a=rtpmap:(\d+) opus\/48000.*$/gimu)) {
    const fmtp = new RegExp(`^a=fmtp:${type} (.*)$`, "mu");
    const parameters = fmtp.exec(asked)?.[1];
    if (parameters === undefined) {
      asked = asked.replace(rtpmap, () => `${rtpmap}\r\na=fmtp:${type} maxaveragebitrate=${bitrate}`);
      continue;
    }
    const kept = parameters.split(";").filter((p) => !p.trim().startsWith("maxaveragebitrate="));
    const before = Number(/maxaveragebitrate=(\d+)/u.exec(parameters)?.[1] ?? bitrate);
    const now = [...kept, `maxaveragebitrate=${Math.min(before, bitrate)}`].join(";");
    asked = asked.replace(fmtp, () => `a=fmtp:${type} ${now}`);
  }
  return asked;
}
