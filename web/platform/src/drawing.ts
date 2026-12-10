// SPDX-License-Identifier: AGPL-3.0-only

// Pictures drawn by code (ADR-0015 §5), so that the repository holds no photo of a third party: flat shapes over a
// vertical gradient, as an SVG document a browser draws without any file. The scenario of the demo (@my/e2e) and the
// sample content of the server's landing page draw their people, photos and emoji with them. A page shows one through
// a `blob:` URL, which the shell's policy allows where it refuses a `data:` one (`img-src 'self' blob:`).

/** An sRGB color as [red, green, blue], each 0 to 255. */
export type RGB = readonly [number, number, number];

/** A shape painted over the gradient, in pixels of the image. */
export type Shape =
  | { kind: "circle"; x: number; y: number; r: number; color: RGB }
  | { kind: "rect"; x: number; y: number; w: number; h: number; color: RGB }
  /** A band whose top edge follows a sine wave, from `y` down to the bottom: hills, waves, a skyline. */
  | { kind: "wave"; y: number; amplitude: number; period: number; phase: number; color: RGB };

/** What to draw: the size, the gradient from the top color to the bottom one, and the shapes in order. */
export type Drawing = {
  width: number;
  height: number;
  top: RGB;
  bottom: RGB;
  shapes: readonly Shape[];
};

const hex = (c: RGB) => `#${c.map((v) => v.toString(16).padStart(2, "0")).join("")}`;

/** The top edge of a wave as an SVG path, sampled every 4 pixels, closed along the bottom. */
function wavePath(d: Drawing, s: Extract<Shape, { kind: "wave" }>): string {
  const points: string[] = [];
  for (let x = 0; x <= d.width; x += 4) {
    const y = s.y + s.amplitude * Math.sin((2 * Math.PI * x) / s.period + s.phase);
    points.push(`${x} ${y.toFixed(1)}`);
  }
  return `M${points.join(" L")} V${d.height} H0Z`;
}

/** The drawing as an SVG document. */
export function drawSVG(d: Drawing): string {
  const shapes = d.shapes.map((s) => {
    switch (s.kind) {
      case "circle":
        return `<circle cx="${s.x}" cy="${s.y}" r="${s.r}" fill="${hex(s.color)}"/>`;
      case "rect":
        return `<rect x="${s.x}" y="${s.y}" width="${s.w}" height="${s.h}" fill="${hex(s.color)}"/>`;
      case "wave":
        return `<path d="${wavePath(d, s)}" fill="${hex(s.color)}"/>`;
    }
  });
  return [
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${d.width} ${d.height}" width="${d.width}" height="${d.height}">`,
    `<defs><linearGradient id="g" x2="0" y2="1"><stop offset="0" stop-color="${hex(d.top)}"/><stop offset="1" stop-color="${hex(d.bottom)}"/></linearGradient></defs>`,
    `<rect width="${d.width}" height="${d.height}" fill="url(#g)"/>`,
    ...shapes,
    "</svg>",
  ].join("");
}

/** The URL of each drawing shown so far. */
const urls = new WeakMap<Drawing, string>();

/**
 * The drawing as a URL of its SVG, for an `<img>` of a page: a `blob:` URL made once per drawing and kept while the
 * page lives, since the same few drawings stay on it. Where there is no document (a page rendered to HTML ahead of
 * its reader), a `data:` URL, which the HTML carries with it.
 */
export function drawingObjectURL(d: Drawing): string {
  let url = urls.get(d);
  if (url === undefined) {
    const svg = drawSVG(d);
    url =
      typeof document === "undefined"
        ? `data:image/svg+xml,${encodeURIComponent(svg)}`
        : URL.createObjectURL(new Blob([svg], { type: "image/svg+xml" }));
    urls.set(d, url);
  }
  return url;
}

const light = (c: RGB): RGB => [
  Math.round(c[0] + (255 - c[0]) * 0.6),
  Math.round(c[1] + (255 - c[1]) * 0.6),
  Math.round(c[2] + (255 - c[2]) * 0.6),
];

/** A person's avatar: a figure in white on a gradient of their color. */
export const portrait = (color: RGB): Drawing => ({
  width: 256,
  height: 256,
  top: light(color),
  bottom: color,
  shapes: [
    { kind: "circle", x: 128, y: 104, r: 52, color: [255, 255, 255] },
    { kind: "circle", x: 128, y: 250, r: 96, color: [255, 255, 255] },
  ],
});

/** A landscape: a sky from `top` to `bottom`, a sun, and three ridges darkening toward the front. */
export const landscape = (top: RGB, bottom: RGB, sun: RGB, ridges: readonly [RGB, RGB, RGB]): Drawing => ({
  width: 640,
  height: 400,
  top,
  bottom,
  shapes: [
    { kind: "circle", x: 448, y: 150, r: 48, color: sun },
    { kind: "wave", y: 230, amplitude: 34, period: 420, phase: 0.6, color: ridges[0] },
    { kind: "wave", y: 290, amplitude: 22, period: 300, phase: 2.1, color: ridges[1] },
    { kind: "wave", y: 345, amplitude: 14, period: 520, phase: 4, color: ridges[2] },
  ],
});

/** A ridge at dawn. */
export const dawn = landscape(
  [246, 199, 161],
  [251, 230, 207],
  [255, 244, 224],
  [
    [201, 143, 123],
    [154, 106, 99],
    [93, 68, 72],
  ],
);

/** A sparkle, the size of a custom emoji. */
export const sparkle: Drawing = {
  width: 64,
  height: 64,
  top: [122, 92, 255],
  bottom: [76, 195, 138],
  shapes: [
    { kind: "circle", x: 32, y: 32, r: 14, color: [255, 211, 77] },
    { kind: "circle", x: 50, y: 14, r: 5, color: [255, 236, 170] },
    { kind: "circle", x: 14, y: 50, r: 4, color: [255, 236, 170] },
  ],
};
