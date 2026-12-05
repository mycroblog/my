// SPDX-License-Identifier: AGPL-3.0-only

// A still image that moves where an animated image may (reduced-motion.tsx): its animated variant is a source of the
// <picture> while it moves, and the still image (the child <img>) shows otherwise and without one. The <picture> stays
// either way, so that the browser picks its image again without drawing the <img> anew.

import type { ReactNode } from "react";
import { useImagesMove } from "./reduced-motion";

/** `children`, the still <img>, inside a <picture> whose source is `animated` when it is given and may move. */
export function MotionPicture({ animated, children }: { animated?: string | undefined; children: ReactNode }) {
  const moves = useImagesMove();
  if (animated === undefined || animated === "") return children;
  return (
    <picture className="contents">
      {moves && <source srcSet={animated} />}
      {children}
    </picture>
  );
}
