// SPDX-License-Identifier: AGPL-3.0-only

// The field of whom a message goes to, as mail writes it: on the raised surface with an entry's corners, its label,
// then each person picked as a chip on the page's surface (their face, their name over their whole handle, and × to
// remove them, a finger's target at every pointer), then where the reader types a name or a handle, which goes on a
// line of its own when its placeholder does not fit beside the chips. What a search of it finds stands under it
// (`FoundRows`).
//
// A chip removed hands the focus on, so that the reader keeps their place: to the × of the chip after it, else of the
// chip before it, else to where they type.

import { createContext, use, useEffect, useRef, type ReactNode, type RefObject } from "react";
import { tv } from "tailwind-variants/lite";
import { IconButton } from "./icon-button";
import { Box, Layers, Row, Stack } from "./layout";

const field = tv({
  slots: {
    root: "rounded-entry bg-surface-raised px-screen-row-inline py-screen-air has-[input:focus-visible]:shadow-focus",
    label: "text-muted-text",
    // A hidden copy of the placeholder under where the reader types makes it as wide as the placeholder, which keeps
    // it on the chips' line or sends it to the next.
    sizer: "invisible font-sans text-body",
    // Its line is as tall as a form's control, so that a field with no chip is a finger's target tall.
    input: [
      "box-border h-control-form appearance-none border-0 bg-transparent p-0 font-sans",
      "text-body leading-(--control-form-height) text-text outline-hidden placeholder:text-muted-text",
      "[&::-webkit-search-cancel-button]:appearance-none",
    ],
    chip: "rounded-entry bg-surface ps-chip-inline",
    handle: "text-start text-caption text-muted-text [overflow-wrap:anywhere]",
  },
});

/** What a chip tells the field it stands in: that it is about to be removed, from its element. */
const Removing = createContext<((chip: HTMLElement) => void) | undefined>(undefined);

/** The chips of the field of `root`, in their order. */
const chipsOf = (root: HTMLElement) => [...root.querySelectorAll<HTMLElement>("[data-recipient-chip]")];

export type RecipientFieldProps = {
  id: string;
  /** Its label (To), shown at the start of its first line. */
  label: string;
  /** What the empty line where the reader types says (a name, or a whole handle). */
  placeholder?: string | undefined;
  /** What the reader typed. */
  value: string;
  onChange: (value: string) => void;
  /** What is typed is shown and not changed: while what the field is for is being sent. */
  readOnly?: boolean | undefined;
  /** The ref of where the reader types, for the focus to come back to it. */
  inputRef?: RefObject<HTMLInputElement | null> | undefined;
  /** The IDs of what describes where the reader types (what its search found, or that it found no one). */
  describedBy?: string | undefined;
  /** The people picked, each a `RecipientChip`, in the order they were picked. */
  children?: ReactNode;
};

export function RecipientField({
  id,
  label,
  placeholder,
  value,
  onChange,
  readOnly = false,
  inputRef,
  describedBy,
  children,
}: RecipientFieldProps) {
  const s = field();
  const root = useRef<HTMLDivElement>(null);
  const own = useRef<HTMLInputElement>(null);
  const input = inputRef ?? own;
  // Where the focus goes once the chip being removed is gone: read before it goes, moved once it has.
  const next = useRef<HTMLElement | null>(null);
  useEffect(() => {
    const to = next.current;
    if (to === null) return;
    next.current = null;
    if (to.isConnected) to.focus();
  });
  const removing = (chip: HTMLElement) => {
    const chips = root.current === null ? [] : chipsOf(root.current);
    const i = chips.indexOf(chip);
    const other = chips[i + 1] ?? chips[i - 1];
    next.current = other?.querySelector<HTMLElement>("button") ?? input.current;
  };
  return (
    <Removing value={removing}>
      <Box as={<div ref={root} className={s.root()} />}>
        <Row wrap align="center" gap="chip-spacing">
          <label htmlFor={id} className={s.label()}>
            {label}
          </label>
          {children}
          <Layers grow="typing">
            <Box as={<span aria-hidden="true" className={s.sizer()} />}>{placeholder}</Box>
            {/* As narrow as a letter by itself, so that the placeholder alone sets how wide it is. */}
            <Box
              full
              className={s.input()}
              as={
                <input
                  ref={input}
                  id={id}
                  type="search"
                  size={1}
                  value={value}
                  placeholder={placeholder}
                  autoComplete="off"
                  spellCheck={false}
                  readOnly={readOnly}
                  aria-describedby={describedBy}
                  onChange={(e) => {
                    onChange(e.currentTarget.value);
                  }}
                />
              }
            />
          </Layers>
        </Row>
      </Box>
    </Removing>
  );
}

export type RecipientChipProps = {
  /** Their face, decorative (`Avatar size="inline" decorative`). */
  avatar: ReactNode;
  /** The name they go by. */
  name: ReactNode;
  /** Their whole handle, `@user@domain`, shown left to right and broken anywhere rather than cut. */
  handle: string;
  /** The name of ×: what it removes (Remove Mika). */
  removeLabel: string;
  onRemove: () => void;
  /** × does nothing: while the message is being sent. */
  isDisabled?: boolean | undefined;
};

/** A person picked in a `RecipientField`: their face, their name over their whole handle, and × to remove them. */
export function RecipientChip({ avatar, name, handle, removeLabel, onRemove, isDisabled = false }: RecipientChipProps) {
  const s = field();
  const removing = use(Removing);
  const chip = useRef<HTMLSpanElement>(null);
  return (
    <Row as={<span ref={chip} data-recipient-chip="" className={s.chip()} />} inline align="center" gap="entry">
      <Row as="span" inline rigid>
        {avatar}
      </Row>
      <Stack as="span" shrink>
        <Box as="bdi">{name}</Box>
        <Box as={<bdi dir="ltr" className={s.handle()} />}>{handle}</Box>
      </Stack>
      <IconButton
        icon="close"
        square
        label={removeLabel}
        isDisabled={isDisabled}
        onPress={() => {
          if (chip.current !== null) removing?.(chip.current);
          onRemove();
        }}
      />
    </Row>
  );
}
