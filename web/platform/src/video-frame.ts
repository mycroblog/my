// SPDX-License-Identifier: AGPL-3.0-only

// A still of a video file, taken in the browser (ADR-0005 §9): the server decodes no video, so the client draws one
// frame of the file it uploads and sends it as the video's poster. The file is read from a `blob:` URL by a video
// element that never joins the page, and the frame is drawn on a canvas, which leaves the file's metadata behind.

/** How long the browser may take over each step (reading the first frame, seeking) before the file goes without one. */
const stepTimeoutMs = 10_000;

/** The moment the frame is of, in seconds: a little after the start, past a black first frame. */
const frameTime = 0.5;

/** Resolves once `video` fires `event`; rejects when it cannot be read, takes too long, or `signal` aborts. */
function next(video: HTMLVideoElement, event: "loadeddata" | "seeked", signal: AbortSignal | undefined): Promise<void> {
  return new Promise((resolve, reject) => {
    const settled = new AbortController();
    const fail = (why: string) => () => {
      settled.abort();
      clearTimeout(timer);
      reject(new Error(`platform: no frame of the video: ${why}`));
    };
    const timer = setTimeout(fail("it took too long"), stepTimeoutMs);
    const once = { signal: settled.signal };
    video.addEventListener(
      event,
      () => {
        settled.abort();
        clearTimeout(timer);
        resolve();
      },
      once,
    );
    video.addEventListener("error", fail("the browser cannot read it"), once);
    signal?.addEventListener("abort", fail("aborted"), once);
  });
}

/**
 * A JPEG of a frame near the start of the video `file`, turned as it plays and scaled down to at most `maxPixels` of
 * area. Undefined where the browser cannot decode the video (HEVC in some), it has no picture, it takes too long, or
 * `signal` aborts.
 */
export async function videoFrame(
  file: Blob,
  { maxPixels, signal }: { readonly maxPixels: number; readonly signal?: AbortSignal | undefined },
): Promise<Blob | undefined> {
  if (signal?.aborted === true) return undefined;
  const url = URL.createObjectURL(file);
  const video = document.createElement("video");
  try {
    video.muted = true;
    video.playsInline = true;
    video.preload = "auto";
    const loaded = next(video, "loadeddata", signal);
    video.src = url;
    await loaded;
    // The middle of a video shorter than twice that moment; a video of unknown length (a recording) keeps its first
    // frame.
    if (Number.isFinite(video.duration)) {
      const sought = next(video, "seeked", signal);
      video.currentTime = Math.min(frameTime, video.duration / 2);
      await sought;
    }
    const { videoWidth: width, videoHeight: height } = video;
    if (width === 0 || height === 0) return undefined;
    const scale = Math.min(1, Math.sqrt(maxPixels / (width * height)));
    const canvas = document.createElement("canvas");
    canvas.width = Math.max(1, Math.floor(width * scale));
    canvas.height = Math.max(1, Math.floor(height * scale));
    const context = canvas.getContext("2d");
    if (context === null) return undefined;
    context.drawImage(video, 0, 0, canvas.width, canvas.height);
    const frame = await new Promise<Blob | null>((resolve) => {
      canvas.toBlob(resolve, "image/jpeg", 0.85);
    });
    return frame ?? undefined;
  } catch {
    return undefined;
  } finally {
    // Lets the file go at once, not when the element is collected.
    video.removeAttribute("src");
    video.load();
    URL.revokeObjectURL(url);
  }
}
