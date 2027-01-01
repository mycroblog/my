// SPDX-License-Identifier: AGPL-3.0-only

// The tooltip: the name of what the page shows as an icon alone, a control (an icon button, a place of the rail) or a
// mark that is none (the globe of a public post). It shows once the pointer has rested on the icon, or at once as the
// keyboard focuses a control, never on touch; after one has shown, the next shows without the wait. It stands over the
// icon and apart from it, or at its side where the icons stand in a column, on the other side where there is no room,
// always whole inside the viewport; under the actions of a post (`TipsBelow`), whose text is right above them. A press, Escape and a scroll close it, so that it never lies beside the menu its
// button opens. It repeats the name assistive technology reads already, so it describes nothing more, and a mark takes
// no stop of Tab for it.

import { tooltip } from "@my/design-tokens";
import { createContext, use, useRef, type ComponentProps, type ReactElement, type ReactNode } from "react";
import { useFocusable } from "react-aria";
import { Tooltip, TooltipContext, TooltipTrigger, type TooltipProps } from "react-aria-components";
import { Icon, type IconName } from "./icons";
import { Box, Row } from "./layout";
import { useReader } from "./locale";
import { usePreviewState } from "./preview";

const SideContext = createContext<"top" | "bottom">("top");

/** The tooltips inside stand under their icons: what is right above the icons is read (a post's text over its actions). */
export function TipsBelow({ children }: { children: ReactNode }) {
  return <SideContext value="bottom">{children}</SideContext>;
}

export type TipProps = {
  /** The name of what the icon does or means. */
  label: ReactNode;
  /**
   * Over the icon, under it (a mark at the viewport's top), or at its side, toward the content (the rail's places);
   * over it by default, or under it inside `TipsBelow`.
   */
  placement?: "top" | "bottom" | "end" | undefined;
  /** Puts the tooltip in a part of a frame, which hides it where the frame shows the name itself. */
  place?: ((bubble: ReactElement<{ className?: unknown }>) => ReactElement) | undefined;
  /** The one element it names: a control of React Aria, or a `TipTarget`. */
  children: ReactNode;
};

/** The tooltip's surface around the name it shows, `tooltip.offset` from what it names. */
export function TipBubble({
  through = false,
  className,
  children,
  ...rest
}: Pick<TooltipProps, "placement" | "triggerRef"> & {
  /** The pointer goes through it, to what it lies over: a grid's other cells. */
  through?: boolean | undefined;
  /** What the part of a frame that it is put in hides it by (`Tip`'s `place`). */
  className?: string | undefined;
  children: ReactNode;
}) {
  const { lang, direction } = useReader(undefined);
  return (
    <Tooltip
      {...rest}
      offset={tooltip.offset}
      className={`rounded-control bg-text px-shell-inset py-shell-toast-inset font-sans text-caption text-surface${through ? " pointer-events-none" : ""}${className === undefined ? "" : ` ${className}`}`}
    >
      <Box lang={lang} dir={direction} max="menu" breaks="anywhere">
        {children}
      </Box>
    </Tooltip>
  );
}

/** Names the icon in `children` in a tooltip. A story's hover or keyboard focus (`Preview`) shows it open. */
export function Tip({ label, placement, place, children }: TipProps) {
  const side = use(SideContext);
  const preview = usePreviewState();
  const bubble = <TipBubble placement={placement ?? side}>{label}</TipBubble>;
  return (
    <TooltipTrigger
      delay={tooltip.delay}
      closeDelay={tooltip.closeDelay}
      {...(preview === "hover" || preview === "focus-visible" ? { isOpen: true } : {})}
    >
      {children}
      {place === undefined ? bubble : place(bubble)}
    </TooltipTrigger>
  );
}

/**
 * What describes a control inside a `Tip` besides its tooltip, which repeats its name: `aria-describedby` without the
 * tooltip's ID.
 */
export function useBesidesTip(): (describedBy: string | undefined) => string | undefined {
  const context = use(TooltipContext);
  const id = context != null && "id" in context ? context.id : undefined;
  return (describedBy) => {
    if (describedBy === undefined || id === undefined) return describedBy;
    const others = describedBy.split(" ").filter((other) => other !== id);
    return others.length === 0 ? undefined : others.join(" ");
  };
}

/** The element of a `Tip` that is no control: the pointer resting on it shows the tooltip, and Tab passes it by. */
export function TipTarget(props: ComponentProps<"span">) {
  const ref = useRef<HTMLSpanElement>(null);
  const { focusableProps } = useFocusable({}, ref);
  const { tabIndex: _stop, "aria-describedby": _name, ...hovered } = focusableProps;
  return <span {...props} {...hovered} ref={ref} />;
}

/**
 * A glyph that stands alone and is no control (a post's visibility, the lock of an account that approves its
 * followers): `label` names it for assistive technology, and in a tooltip. The pointer finds it in the least target's
 * height, which moves nothing around it.
 */
export function NamedGlyph({
  icon,
  label,
  count,
}: {
  icon: IconName;
  label: string;
  /** How many of it there are, after the glyph; `label` says it too. */
  count?: number | undefined;
}) {
  return (
    <Tip label={label}>
      <Row
        as={<TipTarget role="img" aria-label={label} />}
        inline
        rigid
        align="center"
        gap="screen-tab-gap"
        bleedBlock="target-line"
        className="py-target-line"
      >
        <Icon name={icon} place="caption" />
        {count !== undefined && <span aria-hidden="true">{count}</span>}
      </Row>
    </Tip>
  );
}
