// SPDX-License-Identifier: AGPL-3.0-only
import { describe, expect, test } from "bun:test";
import { askBitrate } from "./bitrate";

const sdp = (...lines: string[]) => ["v=0", "m=audio 9 UDP/TLS/RTP/SAVPF 111 0", ...lines, ""].join("\r\n");

describe("askBitrate", () => {
  test("adds the bitrate to the parameters of Opus alone", () => {
    const before = ["a=rtpmap:111 opus/48000/2", "a=fmtp:111 minptime=10;useinbandfec=1", "a=rtpmap:0 PCMU/8000"];
    expect(askBitrate(sdp(...before, "a=fmtp:0 x=1"), 64_000)).toBe(
      sdp(
        before[0] ?? "",
        "a=fmtp:111 minptime=10;useinbandfec=1;maxaveragebitrate=64000",
        before[2] ?? "",
        "a=fmtp:0 x=1",
      ),
    );
  });
  test("gives Opus parameters where it has none", () => {
    expect(askBitrate(sdp("a=rtpmap:109 opus/48000/2", "a=sendrecv"), 64_000)).toBe(
      sdp("a=rtpmap:109 opus/48000/2", "a=fmtp:109 maxaveragebitrate=64000", "a=sendrecv"),
    );
  });
  test("keeps a lower bitrate the other side asks for, and lowers a higher one", () => {
    const asking = (bitrate: number) => sdp("a=rtpmap:111 opus/48000/2", `a=fmtp:111 maxaveragebitrate=${bitrate}`);
    expect(askBitrate(asking(20_000), 64_000)).toBe(asking(20_000));
    expect(askBitrate(asking(510_000), 64_000)).toBe(asking(64_000));
  });
  test("leaves a description without Opus as it is", () => {
    expect(askBitrate(sdp("a=rtpmap:0 PCMU/8000"), 64_000)).toBe(sdp("a=rtpmap:0 PCMU/8000"));
  });
});
