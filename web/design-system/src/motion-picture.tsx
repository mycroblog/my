// SPDX-License-Identifier: AGPL-3.0-only

// A still image that moves when the reader allows motion: its animated variant is a source the browser takes only under
// `prefers-reduced-motion: no-preference`, and the still image (the child <img>) shows otherwise and without one.

import type { ReactNode } from "react";

/** `children`, the still <img>, inside a <picture> whose source is `animated` when it is given. */
export function MotionPicture({ animated, children }: { animated?: string | undefined; children: ReactNode }) {
  if (animated === undefined || animated === "") return children;
  return (
    <picture className="contents">
      <source media="(prefers-reduced-motion: no-preference)" srcSet={animated} />
      {children}
    </picture>
  );
}
