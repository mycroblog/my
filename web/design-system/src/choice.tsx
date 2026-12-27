// SPDX-License-Identifier: AGPL-3.0-only

// The controls of a choice among options: the options as pressable rows on the page's surface, each headed by the
// mark it is answered with, a radio's ring or, where several may be chosen, a checkbox's square; the mark alone, for
// what shows a choice made or to be made without being pressed; an option as it is written, a field headed by that
// mark; a single choice among a few short options side by side, as segments (a period, an amount); and a share of a
// whole as a bar. Every word is the caller's.

import { Fragment, useId, type ReactElement, type ReactNode, type Ref } from "react";
import { tv } from "tailwind-variants/lite";
import { FieldError } from "./form-page";
import { IconButton } from "./icon-button";
import { Box, Layers, Pin, Row, Stack } from "./layout";
import { usePreviewItemStates } from "./preview";

const choice = tv({
  slots: {
    // The options on the page's surface: a row's own padding lines its mark up with the composer's.
    options: "list-none rounded-control bg-surface p-poll-padding",
    // As tall as a form's control on one line; an option that wraps keeps its mark by its first line. Pressed, it
    // takes the surface's pressed step and moves down, as a button does.
    row: [
      "box-border rounded-control px-poll-option-inline py-control-form-line text-body text-text",
      "cursor-pointer has-[input:enabled]:hover:bg-surface-hover has-[input:focus-visible]:shadow-focus",
      "has-[input:enabled]:active:translate-y-press has-[input:enabled]:active:bg-surface-pressed",
      "data-pressed:translate-y-press data-pressed:bg-surface-pressed",
      "has-[input:disabled]:cursor-default",
    ],
    // Over the whole of its row and not drawn: a press or a click anywhere on the option lands on the control itself.
    input: "cursor-pointer opacity-0 disabled:cursor-default",
    label: "[overflow-wrap:anywhere]",
    // What belongs to an option, under it: starting where its mark does, in its words' size, the room under it as
    // tight as an option's own.
    nested: "px-poll-option-inline pb-control-form-line text-body text-text",
    // An option as it is written: its text on the surface it stands on, the ring around it on focus; its line is as
    // tall as the field, which cuts what reaches under a shorter line (the tail of a g).
    field: [
      "h-control-form rounded-control border-0 bg-transparent p-0 font-sans text-body leading-(--control-form-height)",
      "text-text",
      "outline-hidden placeholder:text-muted-text focus-visible:shadow-focus",
    ],
    // The meter's bar (shell.tsx), quieter in a timeline: muted on a track lighter than it.
    track: "h-shell-meter rounded-[calc(var(--shell-meter)/2)] bg-surface-raised",
    bar: "rounded-[calc(var(--shell-meter)/2)] bg-muted-text",
  },
});

const mark = tv({
  base: "box-border size-form-page-check border-[length:var(--composer-mark-line)] border-solid",
  variants: {
    multiple: { false: "rounded-full", true: "rounded-[3px]" },
    on: { false: "", true: "border-text bg-text text-surface" },
    // In results, where nothing is pressed any more: an option not chosen keeps its mark's shape, faint.
    plain: { false: "", true: "" },
  },
  // One border color each (no class merges here): muted to be pressed, faint in results.
  compoundVariants: [
    { on: false, plain: false, class: "border-muted-text" },
    { on: false, plain: true, class: "border-surface-raised-pressed" },
  ],
});

/**
 * The mark an option is answered with: a radio's ring, or a checkbox's square where several may be chosen; on (chosen),
 * knocked out of the text's color, the ring around a dot, the square around a check; `plain` where nothing is pressed
 * any more (results), and an option not chosen keeps its mark's shape, faint. `mixed`, a checkbox over others of which
 * some are checked (select all): the square knocked out around a dash.
 */
export function ChoiceMark({
  multiple,
  on = false,
  plain = false,
  mixed = false,
}: {
  multiple: boolean;
  on?: boolean;
  plain?: boolean;
  mixed?: boolean;
}) {
  return (
    <Layers as="span" center rigid className={mark({ multiple, on: on || mixed, plain })} aria-hidden="true">
      {mixed && multiple && (
        <svg viewBox="0 0 12 12" className="size-poll-mark-check" fill="none" stroke="currentColor" strokeWidth="2">
          <path d="M3 6 L9 6" strokeLinecap="round" />
        </svg>
      )}
      {on &&
        !mixed &&
        (multiple ? (
          <svg viewBox="0 0 12 12" className="size-poll-mark-check" fill="none" stroke="currentColor" strokeWidth="2">
            <path d="M2.5 6.25 L5 8.75 L9.5 3.5" strokeLinecap="round" strokeLinejoin="round" />
          </svg>
        ) : (
          <span className="size-poll-mark-dot rounded-full bg-current" />
        ))}
    </Layers>
  );
}

/** The mark's place: as tall as a line, so that the mark stays by the first line of an option that wraps. */
function MarkPlace({ children }: { children: ReactNode }) {
  return (
    <Row as="span" line rigid align="center">
      {children}
    </Row>
  );
}

/**
 * One option open to a choice; `ref` that of its input, for a list that grows under Show more (`useAddedFocus`);
 * `nested`, what belongs to it, right under it (a setting that only it has: `NestedFields`).
 */
export type ChoiceItem = {
  key: string;
  label: ReactNode;
  ref?: Ref<HTMLInputElement> | undefined;
  nested?: ReactNode;
};

/**
 * The options open to a choice, named `label`: a radio or a checkbox each, as a pressable row headed by its mark;
 * `chosen` are the indexes chosen so far, and `disabled` holds them (an answer in flight). With `id`, the choice as a
 * whole takes the focus when what holds it says it is refused (`focusRefusedField`), its error among `describedBy`.
 */
export function ChoiceList({
  label,
  multiple,
  items,
  chosen,
  onChange,
  disabled = false,
  id,
  describedBy,
}: {
  label: string;
  multiple: boolean;
  items: readonly ChoiceItem[];
  chosen: readonly number[];
  onChange: (chosen: number[]) => void;
  disabled?: boolean;
  id?: string | undefined;
  describedBy?: string | undefined;
}) {
  const s = choice();
  const name = useId();
  const preview = usePreviewItemStates();
  return (
    <Stack
      id={id}
      tabIndex={id === undefined ? undefined : -1}
      role={multiple ? "group" : "radiogroup"}
      aria-label={label}
      aria-describedby={describedBy}
      className={s.options()}
    >
      {items.map((item, i) => {
        const on = chosen.includes(i);
        return (
          <Fragment key={item.key}>
            <Row
              as="label"
              anchor="isolate"
              align="start"
              gap="entry-caption"
              className={s.row()}
              data-pressed={(!disabled && preview[item.key] === "pressed") || undefined}
            >
              <Pin
                cover
                full="both"
                as={
                  <input
                    ref={item.ref}
                    className={s.input()}
                    type={multiple ? "checkbox" : "radio"}
                    name={name}
                    checked={on}
                    disabled={disabled}
                    onChange={() => {
                      if (!multiple) onChange([i]);
                      else onChange(on ? chosen.filter((c) => c !== i) : [...chosen, i].sort((a, b) => a - b));
                    }}
                  />
                }
              />
              <MarkPlace>
                <ChoiceMark multiple={multiple} on={on} />
              </MarkPlace>
              <Box as="span" grow clip="marks" className={s.label()} dir="auto">
                {item.label}
              </Box>
            </Row>
            {item.nested !== undefined && <Box className={s.nested()}>{item.nested}</Box>}
          </Fragment>
        );
      })}
    </Stack>
  );
}

/**
 * An option as it is written: a field named by `label`, headed by the mark it will be answered with (a checkbox's
 * square where several may be chosen, else a radio's ring); its remove at its end, where it may go, and what is wrong
 * with it right under it.
 */
export function ChoiceField({
  value,
  onChange,
  label,
  multiple,
  maxLength,
  remove,
  error,
}: {
  value: string;
  onChange: (value: string) => void;
  label: string;
  multiple: boolean;
  maxLength: number;
  remove?: { label: string; onPress: () => void } | undefined;
  error?: string | undefined;
}) {
  const s = choice();
  const errorId = useId();
  return (
    <>
      <Row align="center" gap="entry-caption">
        <ChoiceMark multiple={multiple} />
        <Box
          as={
            <input
              value={value}
              placeholder={label}
              aria-label={label}
              aria-invalid={error ? true : undefined}
              aria-describedby={error ? errorId : undefined}
              maxLength={maxLength}
              dir="auto"
              onChange={(e) => {
                onChange(e.target.value);
              }}
            />
          }
          grow
          className={s.field()}
        />
        {remove && <IconButton icon="close" label={remove.label} onPress={remove.onPress} />}
      </Row>
      {error && <FieldError id={errorId}>{error}</FieldError>}
    </>
  );
}

/**
 * A segment of a single choice (an answer to an event, a period, an amount), as a secondary button, on the raised
 * surface, and on the page's where it stands on a raised one; chosen, knocked out of the text's color, which no hover
 * changes; or (`quiet`) the chosen one alone on the raised surface, its words strong, the others on the page's with
 * none, for a choice of how figures are shown, which weighs less than the figures under it. Its size: `form`, a form control's height;
 * `target`, a finger's target at every pointer; `compact`, a caption's type, its size its place's.
 */
export const segmentClassName = tv({
  base: [
    "box-border cursor-pointer rounded-control bg-surface-raised font-sans font-label text-text outline-hidden",
    "has-[input:enabled:not(:checked)]:hover:bg-surface-raised-hover",
    "has-[input:enabled:not(:checked)]:active:bg-surface-raised-pressed has-[input:focus-visible]:shadow-focus",
    "has-[input:enabled]:active:translate-y-press",
    "[[data-surface-raised]_&]:bg-surface",
    "[[data-surface-raised]_&]:has-[input:enabled:not(:checked)]:hover:bg-surface-hover",
    "[[data-surface-raised]_&]:has-[input:enabled:not(:checked)]:active:bg-surface-pressed",
    "has-[input:disabled]:cursor-not-allowed has-[input:disabled:not(:checked)]:opacity-disabled",
  ],
  variants: {
    size: {
      form: "min-h-control-form px-control-timeline-inline py-control-form-line text-body",
      target: "min-h-icon-button-touch px-control-timeline-inline py-control-form-line text-body",
      compact: "text-caption",
    },
    quiet: {
      false: [
        "has-[input:checked:enabled]:bg-text [[data-surface-raised]_&]:has-[input:checked:enabled]:bg-text",
        "has-[input:checked]:text-surface",
        // Closed, the segments dim; the chosen one stays knocked out, of the muted text's color, which keeps the
        // surface's words on it at a readable contrast where a dimmed knock-out would not.
        "has-[input:checked:disabled]:bg-muted-text",
        "[[data-surface-raised]_&]:has-[input:checked:disabled]:bg-muted-text",
      ],
      true: [
        "has-[input:not(:checked)]:bg-transparent [[data-surface-raised]_&]:has-[input:not(:checked)]:bg-transparent",
        "has-[input:checked]:font-strong has-[input:checked:disabled]:text-muted-text",
      ],
    },
  },
  defaultVariants: { quiet: false },
});

/**
 * The radio of a segment, over the whole of its label and not drawn: a press or a click anywhere on the segment lands
 * on the control itself, and the label under it shows its state (chosen, focused, disabled). Radios of one `name` are
 * one group to the browser, which the arrow keys move along.
 */
export function CoverRadio<T extends string>({
  name,
  value,
  checked,
  disabled,
  onChange,
}: {
  name: string;
  value: T;
  checked: boolean;
  disabled: boolean;
  onChange: (value: T) => void;
}) {
  return (
    <Pin
      cover
      full="both"
      as={
        <input
          type="radio"
          name={name}
          value={value}
          checked={checked}
          disabled={disabled}
          className="cursor-pointer opacity-0 disabled:cursor-not-allowed"
          onChange={() => {
            onChange(value);
          }}
        />
      }
    />
  );
}

/** One option of a `SegmentChoice`: its value, its words, and a short line under them ("Save 10%"). */
export type SegmentOption<T extends string> = { value: T; label: string; note?: string | undefined };

/**
 * The tracks of the segments, which know their own width: in columns alike, three at most to a row on a phone (four
 * two by two); from a tablet's column, all in one row, each no wider than a few words.
 */
const SEGMENT_TRACKS = {
  1: "grid-cols-[minmax(0,1fr)] @min-[32rem]:grid-cols-[minmax(0,9rem)]",
  2: "grid-cols-[repeat(2,minmax(0,1fr))] @min-[32rem]:grid-cols-[repeat(2,minmax(0,9rem))]",
  3: "grid-cols-[repeat(3,minmax(0,1fr))] @min-[32rem]:grid-cols-[repeat(3,minmax(0,9rem))]",
  4: "grid-cols-[repeat(2,minmax(0,1fr))] @min-[32rem]:grid-cols-[repeat(4,minmax(0,9rem))]",
  5: "grid-cols-[repeat(3,minmax(0,1fr))] @min-[32rem]:grid-cols-[repeat(5,minmax(0,9rem))]",
  6: "grid-cols-[repeat(3,minmax(0,1fr))] @min-[32rem]:grid-cols-[repeat(6,minmax(0,9rem))]",
} as const;

/**
 * The tracks of segments of a few words each (Spread over time | As paid): alike on a phone, and
 * from a tablet's column each as wide as its words, so that they stand on one line where there is room.
 */
const SEGMENT_FIT = {
  1: "grid-cols-[minmax(0,1fr)] @min-[32rem]:grid-cols-[minmax(0,max-content)]",
  2: "grid-cols-[repeat(2,minmax(0,1fr))] @min-[32rem]:grid-cols-[repeat(2,minmax(0,max-content))]",
  3: "grid-cols-[repeat(3,minmax(0,1fr))] @min-[32rem]:grid-cols-[repeat(3,minmax(0,max-content))]",
} as const;

/** The segments, `count` of them, in the tracks of their count; `fit`, each as wide as its words where there is room. */
function SegmentGrid({
  count,
  fit,
  quiet,
  children,
}: {
  count: number;
  fit: boolean;
  quiet: boolean;
  children: ReactNode;
}) {
  // Quiet, each as wide as its words at every width, from the start of the line.
  if (quiet) return <div className="flex flex-wrap gap-hair">{children}</div>;
  const tracks =
    fit && count <= 3
      ? SEGMENT_FIT[Math.max(1, count) as keyof typeof SEGMENT_FIT]
      : SEGMENT_TRACKS[Math.min(6, Math.max(1, count)) as keyof typeof SEGMENT_TRACKS];
  return (
    <div className="@container">
      <div className={`grid gap-entry-caption ${tracks}`}>{children}</div>
    </div>
  );
}

/** A segment, as `as` (its `<label>`, which its radio covers): its words over its note, in its middle. */
function SegmentPlace({ as, children }: { as: ReactElement<{ className?: unknown }>; children: ReactNode }) {
  return (
    <Stack as={as} anchor pack="center" justify="center" className="text-center">
      {children}
    </Stack>
  );
}

const segments = tv({
  slots: {
    label: "[word-break:auto-phrase]",
    name: "text-caption text-muted-text [word-break:auto-phrase]",
    // Among the fields of a form: a field's label (form-page.tsx).
    field: "font-label [word-break:auto-phrase]",
    note: "text-caption font-normal [word-break:auto-phrase]",
    about: "text-caption text-muted-text [word-break:auto-phrase]",
  },
});

/**
 * A single choice among one to six short options, named `label`, side by side as segments (Monthly | Yearly, the
 * amounts of a tip): a radio group the arrow keys move along, each radio over the whole of its segment, a finger's
 * target tall; each its words, and a short note under them; the chosen one knocked out. `about`, under them, says what
 * the choice means and describes it. `shown`, its name stands over it, muted, where the segments alone do not say what
 * is chosen (the period's length beside how payments count), or, as `"label"`, in the look of a field's label, among
 * the fields of a form; `fit`, each segment is as wide as its words where there
 * is room (three at most), for options of a few words; `quiet`, the chosen one alone on the raised surface rather than
 * knocked out, the others plain, each a form control's height and as wide as its words, close under their name, for a choice of how the figures under it are shown (a
 * period, how payments count), which should not outweigh them.
 */
export function SegmentChoice<T extends string>({
  label,
  options,
  value,
  onChange,
  isDisabled = false,
  about,
  shown = false,
  fit = false,
  quiet = false,
}: {
  label: string;
  options: readonly SegmentOption<T>[];
  /** The chosen value; null before one is chosen. */
  value: T | null;
  onChange: (value: T) => void;
  /** No option may be chosen now. */
  isDisabled?: boolean | undefined;
  about?: string | undefined;
  shown?: boolean | "label" | undefined;
  fit?: boolean | undefined;
  quiet?: boolean | undefined;
}) {
  const s = segments();
  const name = useId();
  const aboutId = useId();
  const labelId = useId();
  return (
    <Stack
      gap={quiet ? "hair" : shown === "label" ? "form-page-field-gap" : "entry-line"}
      role="radiogroup"
      {...(shown !== false ? { "aria-labelledby": labelId } : { "aria-label": label })}
      {...(about === undefined ? {} : { "aria-describedby": aboutId })}
    >
      {shown !== false && (
        <span id={labelId} className={shown === "label" ? s.field() : s.name()}>
          {label}
        </span>
      )}
      <SegmentGrid count={options.length} fit={fit} quiet={quiet}>
        {options.map((option) => (
          <SegmentPlace
            key={option.value}
            as={<label className={segmentClassName({ size: quiet ? "form" : "target", quiet })} />}
          >
            <CoverRadio
              name={name}
              value={option.value}
              checked={value === option.value}
              disabled={isDisabled}
              onChange={onChange}
            />
            <span className={s.label()}>{option.label}</span>
            {option.note !== undefined && <span className={s.note()}>{option.note}</span>}
          </SegmentPlace>
        ))}
      </SegmentGrid>
      {about !== undefined && (
        <p id={aboutId} className={s.about()}>
          {about}
        </p>
      )}
    </Stack>
  );
}

/** A share of a whole (0 to 1) as a bar across what holds it, so that the bars of a list compare true. */
export function ShareBar({ share }: { share: number }) {
  const s = choice();
  return (
    <Box as="span" display="block" clip className={s.track()} aria-hidden="true">
      <Box as="span" display="block" full="block" share={share} className={s.bar()} />
    </Box>
  );
}
