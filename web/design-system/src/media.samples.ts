// SPDX-License-Identifier: AGPL-3.0-only

// The pictures of the media stories: landscapes of generated shapes, as data URLs.

const svg = (w: number, h: number, body: string) =>
  `data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${w} ${h}" width="${w * 4}" height="${h * 4}">${body}</svg>`)}`;

/** A landscape of generated shapes, from `top` to `low`, with ridges in `ridge`. */
const scene = (top: string, low: string, ridge: string) =>
  svg(
    160,
    100,
    `<defs><linearGradient id="s" x2="0" y2="1"><stop offset="0" stop-color="${top}"/><stop offset="1" stop-color="${low}"/></linearGradient></defs><rect width="160" height="100" fill="url(#s)"/><circle cx="112" cy="44" r="14" fill="#fff6e0"/><path d="M0 70 L40 52 L80 66 L120 48 L160 62 V100 H0Z" fill="${ridge}"/>`,
  );

export const pictures = {
  dawn: scene("#f6c7a1", "#fbe6cf", "#9a6a63"),
  sea: scene("#7fb3d5", "#d6ecf5", "#3f6f86"),
  forest: scene("#a9d0b0", "#e8f2df", "#4c7650"),
  night: scene("#1d2440", "#4b4f7a", "#2a2b45"),
};

/**
 * A video of one second, a dusk of flat bands (VP9 in WebM, 320 by 180), as a data URL: what a remote video without a
 * poster plays, its first frame drawn in its place.
 */
export const sampleVideo =
  "data:video/webm;base64,GkXfo59ChoEBQveBAULygQRC84EIQoKEd2VibUKHgQJChYECGFOAZwEAAAAAAALnEU2bdLpNu4tTq4QVSalmU6yBoU27i1OrhBZUrmtTrIHYTbuMU6uEElTDZ1OsggEgTbuMU6uEHFO7a1OsggLR7AEAAAAAAABZAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAVSalmsirXsYMPQkBNgI1MYXZmNTguNDUuMTAwV0GNTGF2ZjU4LjQ1LjEwMESJiECPQAAAAAAAFlSua8OuAQAAAAAAADrXgQFzxYjik4KtnPge2JyBACK1nIN1bmSGhVZfVlA5g4EBI+ODhA7msoDgAQAAAAAAAAewggFAuoG0ElTDZ0Cdc3MBAAAAAAAAJ2PAgGfIAQAAAAAAABpFo4dFTkNPREVSRIeNTGF2ZjU4LjQ1LjEwMHNzAQAAAAAAAGJjwItjxYjik4KtnPge2GfIAQAAAAAAACVFo4dFTkNPREVSRIeYTGF2YzU4LjkxLjEwMCBsaWJ2cHgtdnA5Z8iiRaOIRFVSQVRJT05Eh5QwMDowMDowMS4wMDAwMDAwMDAAAB9DtnVBCOeBAKNAuoEAAICCSYNCABPwCzYOOCQcGPYAAMB+ncYQa6+WA1RgAABosNn///n2f+LpLDywCp4ROs2pBIh4om1IRtFVmIsg2yTdDeLt+cdDy3Et91vALvAkJL/hyUMofcfbBnf+u+HBRq00Ebrf6+JB2sP2NDyr/dkCVjQfYrq0kIjwM+z4elQqF+tLZDijSwoGLAd+xcp+A31OAG0XApIPNOdvROr+ezwBAoei/pxMlBGZmU7Gu85jv+WEtqSwAKOWgQD6AIYAQJIcAFkAAAMgAABaNReuEKOWgQH0AIYAQJKcAFgAAAMgAABaNReuEKOWgQLuAIYAQJIcAFkAAAMgAABaNReuEBxTu2uRu4+zgQC3iveBAfGCAcPwgQM=";

/** A video taller than wide, 126 by 180 for one second: a pale band along its top and a green one along its bottom. */
export const samplePortraitVideo =
  "data:video/webm;base64,GkXfo59ChoEBQveBAULygQRC84EIQoKEd2VibUKHgQJChYECGFOAZwEAAAAAAAJdEU2bdLpNu4tTq4QVSalmU6yBoU27i1OrhBZUrmtTrIHYTbuMU6uEElTDZ1OsggEfTbuMU6uEHFO7a1OsggJH7AEAAAAAAABZAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAVSalmsirXsYMPQkBNgI1MYXZmNTguNDUuMTAwV0GNTGF2ZjU4LjQ1LjEwMESJiECPQAAAAAAAFlSua8KuAQAAAAAAADnXgQFzxYgQRsANpOSwy5yBACK1nIN1bmSGhVZfVlA5g4EBI+ODhB3NZQDgAQAAAAAAAAawgX66gbQSVMNnQJ1zcwEAAAAAAAAnY8CAZ8gBAAAAAAAAGkWjh0VOQ09ERVJEh41MYXZmNTguNDUuMTAwc3MBAAAAAAAAYmPAi2PFiBBGwA2k5LDLZ8gBAAAAAAAAJUWjh0VOQ09ERVJEh5hMYXZjNTguOTEuMTAwIGxpYnZweC12cDlnyKJFo4hEVVJBVElPTkSHlDAwOjAwOjAxLjAwMDAwMDAwMAAAH0O2dUB/54EAo+SBAACAgkmDQgAH0As2ADgkHBhUAAAwcAAAfIsf/9VgDf//wRB//1gcdUTe9b//0QWkmb//Dv/UQnwY/9+E+PSGgd51VzzSkFXJvzQCye5//cQPhUr5+uvQ2vxM6+5Sv5E+8hVoo5SBAfQAhgBAkpwASoAAAyAAAFofcBxTu2uRu4+zgQC3iveBAfGCAcLwgQM=";
