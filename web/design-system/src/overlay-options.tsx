// SPDX-License-Identifier: AGPL-3.0-only

// The live options of how a menu's popover stands off a surface of its own tone in dark, such as a modal under it
// (#3659), which a story offers the decider. Light keeps the menu as it is in each. Until the pick, no look is the
// menu's own; the pick moves into the menu (or the overlay's shadow token) and this file and its subpath go.

import { createContext, useContext, type ReactNode } from "react";

/**
 * How a popover stands off what is under it in dark: a hairline of the text's color around it, a deeper shadow with
 * a tight rim of black, or its surface a step up (the raised surface), its items' hover and press a step up again.
 */
export type OverlayLook = "edge" | "deep" | "step";

const LookContext = createContext<OverlayLook | undefined>(undefined);

/** Shows the menus inside in a look of the options. */
export function OverlayOptions({ look, children }: { look: OverlayLook; children: ReactNode }) {
  return <LookContext value={look}>{children}</LookContext>;
}

/** The look of the options the menus inside show, if any. */
export const useOverlayLook = () => useContext(LookContext);

// Each keeps light as `shadow-overlay` and `bg-surface` draw it. Edge adds a 1px ring of the text's color at 14%
// outside the panel. Deep adds to the overlay's shadow a 2px rim of black at 90% and a wide one, 16px down and 48px
// blurred, at 70%, of black (the press tokens' shade, until the pick moves it into the shadow's token). Step draws the
// panel on the raised surface.
const panels: Record<OverlayLook, string> = {
  edge: "shadow-[0_0_0_1px_light-dark(transparent,color-mix(in_srgb,var(--color-text)_14%,transparent)),var(--shadow-overlay)]",
  // One string, so that Tailwind finds the class in the source.
  deep: "shadow-[0_0_2px_light-dark(transparent,color-mix(in_srgb,var(--press-shade)_90%,transparent)),0_16px_48px_light-dark(transparent,color-mix(in_srgb,var(--press-shade)_70%,transparent)),var(--shadow-overlay)]",
  step: "bg-[color:light-dark(var(--color-surface),var(--color-surface-raised))]",
};

/** A popover panel's classes in the look of the options: its shadow, or its surface, in place of the menu's own. */
export function overlayPanel(look: OverlayLook | undefined, paint: string): string {
  if (look === undefined) return paint;
  const own = look === "step" ? /\bbg-surface\b/ : /\bshadow-overlay\b/;
  return paint.replace(own, panels[look]);
}

// On the raised panel, an item hovered or focused takes the raised surface's hover step, pressed its pressed step, so
// that it still steps up from the panel.
const stepItems = {
  hover: "bg-[color:light-dark(var(--color-surface-raised),var(--color-surface-raised-hover))]",
  pressed:
    "translate-y-press bg-[color:light-dark(var(--color-surface-raised-hover),var(--color-surface-raised-pressed))]",
} as const;

/**
 * The classes of an item's state in the look of the options, or undefined for the menu's own: with them, the menu
 * draws the item at rest and adds them.
 */
export function overlayItem(look: OverlayLook | undefined, state: "rest" | "hover" | "pressed"): string | undefined {
  return look === "step" && state !== "rest" ? stepItems[state] : undefined;
}
