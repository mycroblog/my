// SPDX-License-Identifier: AGPL-3.0-only

// A QR code. The sign-in screen shows one, so this module imports only what every page loads (web/app/vite.config.ts).

import type { Ref } from "react";
import { tv } from "tailwind-variants/lite";
import { Box, Row } from "./layout";

const frame = tv({
  slots: {
    // A QR code is dark on light whatever the scheme, or a camera does not read it.
    // Where the screen moves the focus to the code, the frame shows the ring a keyboard's focus shows.
    root: "rounded-control bg-surface p-screen-air text-text [color-scheme:light] has-focus-visible:shadow-focus",
    modules: "size-screen-qr fill-current outline-hidden",
  },
});

/**
 * A QR code for a camera to read (the key of an authenticator app), named by `label`: the dark modules of `path`,
 * one unit a module, in a square view box of `size` modules that holds the quiet zone, dark on light in either
 * scheme. With `focusRef` the code takes the focus a screen moves to it, as when it replaces the button that showed it.
 */
export function QrFrame({
  label,
  size,
  path,
  focusRef,
}: {
  label: string;
  size: number;
  path: string;
  focusRef?: Ref<SVGSVGElement>;
}) {
  const s = frame();
  return (
    <Row justify="start">
      <Box className={s.root()}>
        <Box
          display="block"
          as={
            <svg
              ref={focusRef}
              role="img"
              aria-label={label}
              tabIndex={focusRef ? -1 : undefined}
              viewBox={`0 0 ${String(size)} ${String(size)}`}
              shapeRendering="crispEdges"
              className={s.modules()}
            />
          }
        >
          <path d={path} />
        </Box>
      </Box>
    </Row>
  );
}
