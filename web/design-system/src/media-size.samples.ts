// SPDX-License-Identifier: AGPL-3.0-only

// The pictures of the media-size story: line drawings in grays, each of its own proportions, as data URLs. A frame just
// inside the edge, the two diagonals and a ring around the proportions show at a glance how much of a picture a box
// cuts away: a picture drawn whole keeps its frame on four sides, and its diagonals end in its corners. A video's frame
// keeps its middle free for the play disc, its proportions under it.

/** A drawing `width` by `height` px, named by its proportions. */
export type Sketch = { src: string; width: number; height: number; label: string };

function sketch(width: number, height: number, label: string, video = false): Sketch {
  const short = Math.min(width, height);
  const inset = short * 0.05;
  const line = short * 0.012;
  const ring = short * 0.24;
  const body = [
    `<rect width="${width}" height="${height}" fill="#d6d6d6"/>`,
    `<g fill="none" stroke="#8c8c8c" stroke-width="${line}">`,
    `<rect x="${inset}" y="${inset}" width="${width - inset * 2}" height="${height - inset * 2}"/>`,
    `<path d="M0 0 L${width} ${height} M${width} 0 L0 ${height}"/>`,
    `</g>`,
    video
      ? `<rect x="${width / 2 - ring}" y="${height * 0.85 - short * 0.07}" width="${ring * 2}" height="${short * 0.14}" fill="#d6d6d6"/>`
      : `<circle cx="${width / 2}" cy="${height / 2}" r="${ring}" fill="#d6d6d6" stroke="#8c8c8c" stroke-width="${line}"/>`,
    `<text x="${width / 2}" y="${video ? height * 0.85 : height / 2}" text-anchor="middle" dominant-baseline="central" font-family="system-ui, sans-serif" font-size="${short * (video ? 0.11 : 0.16)}" font-weight="600" fill="#4d4d4d">${label}</text>`,
  ].join("");
  return {
    src: `data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${width} ${height}" width="${width}" height="${height}">${body}</svg>`)}`,
    width,
    height,
    label,
  };
}

export const sketches = {
  /** A landscape photograph. */
  photo: sketch(1500, 1000, "3:2"),
  /** A portrait photograph. */
  portrait: sketch(900, 1200, "3:4"),
  /** A panorama. */
  panorama: sketch(1800, 600, "3:1"),
  /** A phone's screenshot. */
  screenshot: sketch(900, 1600, "9:16"),
  /** A wide picture, as a camera's video is. */
  frame: sketch(1600, 900, "16:9"),
  /** A video's frame. */
  clip: sketch(1600, 900, "16:9", true),
  square: sketch(1200, 1200, "1:1"),
  classic: sketch(1200, 900, "4:3"),
} as const;
