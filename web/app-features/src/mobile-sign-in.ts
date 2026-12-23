// SPDX-License-Identifier: AGPL-3.0-only

// The link that the mobile app takes to sign in to a server, and its QR code: for the settings and the sign-in screen.

/**
 * The link to sign in to the server at `domain` in the mobile app, for `username` where one is given; undefined where
 * either is none the app takes. Only the public server authority and the local handle belong in it.
 */
export function mobileSignIn(domain: string, username?: string): string | undefined {
  if (username !== undefined && !/^[A-Za-z0-9_]{1,30}$/.test(username)) return;
  const parts = /^([A-Za-z0-9.-]{1,253})(?::([1-9][0-9]{0,4}))?$/.exec(domain);
  if (!parts || !parts[1] || (parts[2] && Number(parts[2]) > 65535)) return;
  const host = parts[1].toLowerCase();
  const labels = host.split(".");
  if (host !== "localhost" && (labels.length < 2 || !/^[a-z]/.test(labels.at(-1) ?? ""))) return;
  if (labels.some((label) => !/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(label))) return;
  return `mycroblog://${username === undefined ? "" : `${username}@`}${domain.toLowerCase()}/login`;
}

/** A QR code as QrFrame draws it. */
export type QrCode = { size: number; path: string };

/** The QR code of `link`, made on this device: its dark modules as one path, one unit a module, with the quiet zone. */
export async function qrOf(link: string): Promise<QrCode> {
  const { encode } = await import("uqr");
  const { size, data } = encode(link, { border: 4, ecc: "M" });
  const path = data
    .map((row, y) => row.map((dark, x) => (dark ? `M${String(x)} ${String(y)}h1v1h-1z` : "")).join(""))
    .join("");
  return { size, path };
}
