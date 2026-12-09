// SPDX-License-Identifier: AGPL-3.0-only

// The finance views (ADR-0067, FR-902, FR-905, FR-916, FR-917): a table of figures that a screen reader reads cell by
// cell, each cell with its row's head and its column's name. One part serves every view: the totals per period (a
// week, a month or a year a row; costs, income and the balance its columns), and a period's breakdown (a provider,
// a category and a currency a row, a provider named once over its categories). Totals are per currency and never
// converted (ADR-0067 §6): a cell holds a figure a currency, one under another. A figure from an estimate carries the
// estimate's glyph on its own line, read as the app's word for it, which a line under the table says once beside the
// glyph; the table's rules (how its periods are cut, how a cost longer than a month counts) stand there too, from the
// screen. Where a bar draws a comparison the figures do not show at a glance (a period's costs against its income, in
// one currency), a bar under each figure draws its share of the table's largest: a chart that adds nothing the figures
// do not say, hidden from assistive technology. The app gives `share` only there.
//
// Where the server has a base currency (ADR-0067 §24), a cell leads with its amount converted to it, an estimate
// marked by "≈" and read as the app's word for it, a remainder in a currency with no rate added after it ("≈ ¥18,000 +
// €12.00"), on one line where there is room; its bar right under that line; the amounts it converted in their own
// currencies under them, muted, joined by "+", read after the app's word for where the amount comes from. A sum breaks
// only before a "+". A line under the table says once what "≈" means and links to the rates in use. Such a table sizes
// its columns of figures by what they hold, the rows' heads taking the room left, and its bars are of one length, so
// that they compare true across columns of different widths.
//
// The app formats every amount (`Intl.NumberFormat` in its currency) and every period (`Intl.DateTimeFormat`,
// `formatRange`), and gives every word: these parts lay them out. A provider's name is the operator's (`dir="auto"`).
// A choice of the period's length, or of how a cost longer than a month is counted, is a `SegmentChoice` (choice.tsx).

import { createContext, Fragment, use, useId, type HTMLAttributes, type ReactNode, type RefCallback } from "react";
import { Link } from "react-aria-components";
import { tv } from "tailwind-variants/lite";
import { wordPress } from "./button";
import { ShareBar } from "./choice";
import { CodeText } from "./code-text";
import { Icon } from "./icons";
import { Box, Row, Spoken, Stack } from "./layout";

/** A column of a table: its name, and whether it holds figures, which stand at its end. */
export type FinanceColumn = { label: string; figures?: boolean | undefined };

/** A figure, as the app formats it in its currency; marked where it comes from an estimate. */
export type FinanceFigure = string | { shown: string; estimated?: boolean | undefined };

/**
 * A cell of figures: an amount a currency; `estimated`, all of them come from an estimate; their bar's share (0 to
 * 1) of the table's largest figure, where a bar compares what the figures do not (costs against income, one currency);
 * a cell of more than one figure draws none.
 */
export type FinanceFigures = {
  figures: readonly FinanceFigure[];
  /**
   * The amount converted to the base currency, as the app formats it ("¥19,150"), and the amounts of currencies with
   * no rate it leaves out ("€12.00"): the cell leads with their sum, `figures` (the amounts it converted) under it,
   * muted. `exact`, it converted nothing (the base currency's amount and those with no rate): their sum is no estimate.
   * Only where the server has a base currency.
   */
  converted?:
    | {
        shown?: string | undefined;
        unconverted?: readonly string[] | undefined;
        exact?: boolean | undefined;
      }
    | undefined;
  estimated?: boolean | undefined;
  share?: number | undefined;
};

/**
 * A cell: words (a category); words over a muted note, which may hold a link (when a rate was recorded, over who gave
 * it); or figures.
 */
export type FinanceCell = string | { words: string; note: ReactNode } | FinanceFigures;

/**
 * The tracks of the table, by how many columns follow the rows' heads, which know the table's own width. Narrow (a
 * phone): those columns alike, the head of a row on a line of its own over its cells. Wide (a tablet's column and
 * wider): the heads down the start taking the room left, then the columns alike, each as wide as a few figures or as
 * its widest, so that the bars of every column compare true.
 */
const TRACKS = {
  1: "grid-cols-[minmax(0,1fr)] @min-[16rem]:grid-cols-[minmax(0,1fr)_minmax(max-content,7.5rem)]",
  2: "grid-cols-[repeat(2,minmax(0,1fr))] @min-[20rem]:grid-cols-[minmax(0,1fr)_repeat(2,minmax(max-content,6.5rem))]",
  3: "grid-cols-[repeat(3,minmax(0,1fr))] @min-[30rem]:grid-cols-[minmax(max-content,1fr)_repeat(3,minmax(max-content,7rem))]",
  4: "grid-cols-[repeat(4,minmax(0,1fr))] @min-[34rem]:grid-cols-[minmax(max-content,1fr)_repeat(4,minmax(max-content,6.5rem))]",
} as const;

type Count = keyof typeof TRACKS;

/**
 * The tracks of a table of converted amounts, whose sums are wider than a figure: its columns of figures as wide as
 * what they hold where there is room (narrow, sharing what is left alike), the heads taking the room left.
 */
const FITTED = {
  1: "grid-cols-[minmax(0,1fr)] @min-[16rem]:grid-cols-[minmax(min-content,1fr)_auto]",
  2: "grid-cols-[repeat(2,auto)] @min-[20rem]:grid-cols-[minmax(min-content,1fr)_repeat(2,auto)]",
  3: "grid-cols-[repeat(3,auto)] @min-[30rem]:grid-cols-[minmax(min-content,1fr)_repeat(3,auto)]",
  4: "grid-cols-[repeat(4,auto)] @min-[34rem]:grid-cols-[minmax(min-content,1fr)_repeat(4,auto)]",
} as const satisfies Record<Count, string>;

/**
 * Where a table of so many columns sets its rows side by side, its heads down the start: as soon as its columns fit
 * beside a head (a phone holds one or two), as a class each, written out for Tailwind to find.
 */
const WIDE = {
  head: {
    1: "col-span-full min-w-0 @min-[16rem]:col-span-1",
    2: "col-span-full min-w-0 @min-[20rem]:col-span-1",
    3: "col-span-full min-w-0 @min-[30rem]:col-span-1",
    4: "col-span-full min-w-0 @min-[34rem]:col-span-1",
  },
  line: {
    1: "@min-[16rem]:gap-y-0",
    2: "@min-[20rem]:gap-y-0",
    3: "@min-[30rem]:gap-y-0",
    4: "@min-[34rem]:gap-y-0",
  },
} as const satisfies Record<string, Record<Count, string>>;

/**
 * The tracks of a table whose heads are short (a date) and whose first column is words with a note under them (when a
 * rate was recorded, by whom): narrow, as `TRACKS`; wide, the heads and the other columns as wide as they are, the
 * first column taking the room left, so that its words and its note each keep to a line.
 */
const SHORT_HEADS = {
  1: "grid-cols-[minmax(0,1fr)] @min-[16rem]:grid-cols-[max-content_minmax(0,1fr)]",
  2: "grid-cols-[repeat(2,minmax(0,1fr))] @min-[20rem]:grid-cols-[max-content_minmax(0,1fr)_max-content]",
  3: "grid-cols-[repeat(3,minmax(0,1fr))] @min-[30rem]:grid-cols-[max-content_minmax(0,1fr)_repeat(2,max-content)]",
  4: "grid-cols-[repeat(4,minmax(0,1fr))] @min-[34rem]:grid-cols-[max-content_minmax(0,1fr)_repeat(3,max-content)]",
} as const satisfies Record<Count, string>;

/**
 * The tracks of a table whose heads are short at every width (a month's "Nov" under its year's heading): the heads as
 * wide as the widest, beside the columns on a phone too, so that a row keeps to one line where its figures fit.
 */
const INLINE_HEADS = {
  1: "grid-cols-[max-content_minmax(min-content,1fr)]",
  2: "grid-cols-[max-content_repeat(2,minmax(min-content,1fr))]",
  3: "grid-cols-[max-content_repeat(3,minmax(min-content,1fr))]",
  4: "grid-cols-[max-content_repeat(4,minmax(min-content,1fr))]",
} as const satisfies Record<Count, string>;

const countOf = (columns: number): Count => Math.min(4, Math.max(1, columns)) as Count;

/**
 * The table's frame, which knows its own width: its rows one under another, on its tracks (`fitted`, those of
 * converted amounts; `shortHeads`, those of short heads), what they hold set in by a row's inset. It reaches past its container by that inset, so that
 * what the rows hold lines up with what stands above and below the table; `contained`, it keeps within it; `dense`,
 * its columns closer on a narrow phone, where an amount of several currencies with its sign must still fit (320px).
 */
function FinanceFrame({
  columns,
  contained,
  fitted,
  shortHeads,
  inlineHeads,
  dense,
  className,
  ...rest
}: HTMLAttributes<HTMLDivElement> & {
  columns: number;
  contained: boolean;
  fitted: boolean;
  shortHeads: boolean;
  inlineHeads: boolean;
  dense: boolean;
  className: string;
}) {
  // Dense on a narrow phone, a step down as well, so that three columns of sums fit at 320px in every language.
  const gap = dense
    ? "gap-x-entry-line @max-[24rem]:text-caption @min-[24rem]:gap-x-entry-avatar"
    : "gap-x-entry-avatar";
  const tracks = (inlineHeads ? INLINE_HEADS : fitted ? FITTED : shortHeads ? SHORT_HEADS : TRACKS)[countOf(columns)];
  return (
    <div className="@container">
      <div {...rest} className={`${className} ${contained ? "" : "-mx-screen-row-inline"} grid ${gap} ${tracks}`} />
    </div>
  );
}

/**
 * A row of the table, on the table's tracks, a little air above and below it. `head`, the row of the columns' names;
 * `continued`, a row of the same head as the one above (a provider's next category), close under it; `total`, the row
 * that sums the others, set in by a row's inset as a margin, so that its rule is as long as its words.
 */
function FinanceLine({
  head = false,
  continued = false,
  total = false,
  opens = false,
  tight = false,
  className,
  ...rest
}: HTMLAttributes<HTMLDivElement> & {
  head?: boolean;
  continued?: boolean;
  total?: boolean;
  /** The row is one link, whose press reaches over it (`Box reach`): the anchor of that reach. */
  opens?: boolean;
  /** The row belongs to the group above it: close under it, as a continued row is. */
  tight?: boolean;
  className: string;
}) {
  const { columns, inline, dense } = use(TableContext);
  const wide = inline ? "gap-y-0" : WIDE.line[countOf(columns.length)];
  const shown = head
    ? "pb-screen-air"
    : continued || tight
      ? `pb-screen-row-block ${wide}`
      : dense
        ? `gap-y-hair pt-hair pb-screen-row-block ${wide}`
        : `gap-y-entry-line py-screen-row-block ${wide}`;
  return (
    <div
      {...rest}
      className={`${className} col-span-full grid grid-cols-subgrid items-start ${shown} ${total ? "mx-screen-row-inline" : ""} ${opens ? "relative" : ""}`}
    />
  );
}

const PLACE = {
  // The head of a row, and the name of the heads' column: narrow, a line of its own; wide, the first column (WIDE).
  head: "",
  corner: "",
  // A cell of figures, at its column's end.
  figures: "min-w-0 justify-self-stretch text-end",
  // A cell of words, from its column's start.
  words: "min-w-0 text-start",
} as const;

/**
 * Where a cell stands in its row; `lines`, a cell of a table of converted amounts, on its row's three lines (a sum, its
 * bar, the amounts it converted), which every cell of the row shares, so that the bars of a row stand on one line.
 */
function FinancePlace({
  at,
  lines = false,
  indent = false,
  className,
  ...rest
}: {
  at: keyof typeof PLACE;
  lines?: boolean;
  /** A head set in by a row's inset, under the group it belongs to (a provider under its category). */
  indent?: boolean;
  className: string;
} & HTMLAttributes<HTMLElement>) {
  const { columns, inline } = use(TableContext);
  const heads = at === "head" || at === "corner";
  const wide = heads ? (inline ? "min-w-0" : WIDE.head[countOf(columns.length)]) : "";
  const inset = indent ? "ps-screen-row-inline" : "";
  const shared = lines ? "row-span-3 grid grid-rows-subgrid items-start gap-y-hair" : "";
  return <div {...rest} className={`${className} ${PLACE[at]} ${wide} ${shared} ${inset}`} />;
}

/**
 * The lines of a cell on its row's lines (`FinancePlace` with `lines`): the bar on the second, of one length at the
 * cell's end, so that it compares true across columns of different widths, and shorter on a phone, so that a column
 * of one amount (the income) leaves its room to the sums beside it; the amounts it converted on the third.
 */
const LINE = {
  bar: "row-start-2 ms-auto block w-[4.5rem] max-w-full @min-[30rem]:w-[6.5rem]",
  from: "row-start-3",
} as const;

/** A line of a cell, `at` its place on the row's lines where the cell is on them (`lines`). */
function FinanceCellLine({
  at,
  lines,
  className,
  ...rest
}: {
  at: keyof typeof LINE;
  lines: boolean;
  className: string;
} & HTMLAttributes<HTMLSpanElement>) {
  return <span {...rest} className={`${className} ${lines ? LINE[at] : ""}`} />;
}

const table = tv({
  slots: {
    root: "text-body text-text",
    // The amounts in their own currencies under a converted one: muted, a step down, breaking only before a "+".
    from: "text-caption text-muted-text",
    column: "text-caption text-muted-text [word-break:auto-phrase]",
    head: "[word-break:auto-phrase]",
    caption: "text-caption text-muted-text [word-break:auto-phrase]",
    // A note under a cell's words: wrapped to the words' width, never widening its column past them.
    cellNote: "text-caption text-muted-text [contain:inline-size] [word-break:auto-phrase]",
    figure: "tabular-nums whitespace-nowrap",
    glyph: "text-muted-text",
    note: "text-caption text-muted-text [word-break:auto-phrase]",
    line: "px-screen-row-inline",
    // A row that opens what it heads (a month's detail): its head the link, whose press reaches over the row, which
    // answers it with the page's hovered and pressed surfaces.
    opens: [
      "rounded-control",
      "has-[[data-row-link][data-hovered]]:bg-surface-hover has-[[data-row-link][data-focus-visible]]:shadow-focus",
      "has-[[data-row-link][data-pressed]]:bg-surface-pressed",
    ],
    rowLink: ["text-text underline decoration-1 underline-offset-[0.15em] outline-hidden", wordPress],
    // A row that heads a group of rows and sums them (a category over its providers): strong, with no rule.
    group: "font-strong",
    // The row of what the screen shows (the month open above the list): on the raised surface, its head strong.
    current: "rounded-control bg-surface-raised [&_[role=rowheader]]:font-strong",
    // The row that sums the others: strong, under a rule as long as its words, which stand where the rows' do
    // (FinanceLine sets it in); no surface of its own, whose edges would differ from the screen's other surfaces. The
    // rule is the raised surface's tone, the page's where the table stands on a raised surface.
    total: [
      "border-0 border-t border-solid border-surface-raised font-strong",
      "[[data-surface-raised]_&]:border-surface",
    ],
  },
});

/** What the table gives its rows: its columns, and the word that marks an estimate. */
const TableContext = createContext<{
  readonly columns: readonly FinanceColumn[];
  readonly estimated: string;
  readonly converted: FinanceConverted | undefined;
  /** The heads stand beside the columns at every width (`inlineHeads`). */
  readonly inline: boolean;
  /** Its rows stand close, as a statement's rows within a group do (`dense`). */
  readonly dense: boolean;
}>({
  columns: [],
  estimated: "",
  converted: undefined,
  inline: false,
  dense: false,
});

/** The words of a table whose cells lead with an amount converted to the base currency. */
export type FinanceConverted = {
  /** The word read for "≈" ("About"). */
  about: string;
  /** The word read before the amounts in their own currencies ("From"). */
  from: string;
  /**
   * The line under the table after "≈", which says what it means and leads to the rates in use ("Converted to JPY at
   * the rates in use. Rates"): the app gives its link. None where another table of the screen says it once.
   */
  note?: ReactNode;
};

/** The mark of an amount converted to the base currency, for the eye: a screen reader hears the table's word. */
function AboutMark() {
  return <span aria-hidden="true">≈{"\u00a0"}</span>;
}

/** A sign of a negative amount as the app formats it, which a "−" between amounts stands for. */
const negative = /^[−-]/u;

/**
 * Amounts added up, each held together with its sign, the line breaking only between them: "+" before a positive one, "−" before
 * a negative one, its own sign taken off ("¥7,950 − US$44.10").
 */
function Added({ amounts }: { amounts: readonly string[] }) {
  const s = table();
  return amounts.map((amount, i) => {
    const subtracted = i > 0 && negative.test(amount);
    // The sign with the amount after it, so that a line that breaks starts with it.
    return (
      <span key={amount}>
        {i > 0 && " "}
        <span className={s.figure()}>
          {i > 0 && (subtracted ? "− " : "+ ")}
          {subtracted ? amount.replace(negative, "") : amount}
        </span>
      </span>
    );
  });
}

/** The glyph that marks a figure from an estimate. */
function EstimateMark() {
  const s = table();
  return (
    <Row as="span" inline rigid className={s.glyph()}>
      <Icon name="estimate" place="caption" />
    </Row>
  );
}

/** Whether a row is the one that sums the others. */
const TotalContext = createContext(false);

export type FinanceTableProps = {
  /** What the table is, for assistive technology ("Totals by month"). */
  label: string;
  /** The name of the rows' heads' column ("Month", "Provider"), over the columns' names on a narrow table. */
  head: string;
  /** The columns after the heads, one to four: "Costs", "Income", "Balance"; "Category", "Amount". */
  columns: readonly FinanceColumn[];
  /**
   * The word read with a figure from an estimate ("Estimate"), said once under the table beside the estimate's glyph:
   * give it where the table holds an estimate.
   */
  estimated?: string | undefined;
  /**
   * The table's rules, short, under it and describing it: how its periods are cut (dates with no time zone, the week
   * from Monday, each provider's billing period), how a cost longer than a month counts.
   */
  about?: string | undefined;
  /** The `FinanceRow`s, in the order of their periods, the latest first, or of the breakdown. */
  children: ReactNode;
  /** The row that sums the others (a `FinanceRow`), last, under a rule. */
  total?: ReactNode;
  /** Its cells lead with an amount converted to the base currency: the words for it, and the line under the table. */
  converted?: FinanceConverted | undefined;
  /**
   * Its rows keep within its own width, for a place with no room past its edges (the
   * column beside the main one); by default they reach past it by a row's inset, so that their words line up with what
   * stands above and below.
   */
  contained?: boolean | undefined; /**
   * Its heads are short (a date) and its first column is words over a note (when a rate was recorded, by whom): the
   * heads as wide as they are, the first column taking the room left.
   */
  shortHeads?: boolean | undefined;
  /**
   * Its heads are short at every width (a month's "Nov" under its year's heading): beside the columns on a phone too,
   * a caption under its head.
   */
  inlineHeads?: boolean | undefined;
  /**
   * Its rows stand as close as a statement's rows within a group, for a list of periods whose cells are a line each
   * (a converted sum alone): a row of two lines (a caption under its head) keeps more room between rows than within it.
   */
  dense?: boolean | undefined;
};

/**
 * A table of figures, named `label`: a row a period (or a line of a breakdown), its head the row's header; a column
 * a kind of figure. For assistive technology it is a table whose every cell is read with its row's head and its
 * column's name ("November 2026, Costs, ¥12,300, US$45.67, Estimate"); its first row the columns' names.
 */
export function FinanceTable({
  label,
  head,
  columns,
  estimated,
  about,
  children,
  total,
  converted,
  contained = false,
  shortHeads = false,
  inlineHeads = false,
  dense = false,
}: FinanceTableProps) {
  const s = table();
  const aboutId = useId();
  return (
    <Stack gap="entry-line">
      <FinanceFrame
        role="table"
        aria-label={label}
        {...(about === undefined ? {} : { "aria-describedby": aboutId })}
        columns={columns.length}
        contained={contained}
        fitted={converted !== undefined}
        shortHeads={shortHeads}
        inlineHeads={inlineHeads}
        dense={dense}
        className={s.root()}
      >
        <TableContext value={{ columns, estimated: estimated ?? "", converted, inline: inlineHeads, dense }}>
          <FinanceLine role="row" head className={s.line()}>
            <FinancePlace at="corner" role="columnheader" className={s.column()}>
              {head}
            </FinancePlace>
            {columns.map((column) => (
              <FinancePlace
                key={column.label}
                at={column.figures === true ? "figures" : "words"}
                role="columnheader"
                className={s.column()}
              >
                {column.label}
              </FinancePlace>
            ))}
          </FinanceLine>
          {children}
          {total !== undefined && <TotalContext value>{total}</TotalContext>}
        </TableContext>
      </FinanceFrame>
      {(estimated !== undefined || about !== undefined || converted?.note !== undefined) && (
        <Stack gap="hair">
          {converted?.note !== undefined && (
            <p className={s.note()}>
              <AboutMark />
              {converted.note}
            </p>
          )}
          {estimated !== undefined && (
            // What the glyph means, for the eye: a screen reader hears the word with each figure.
            <Row align="center" gap="hair" className={s.note()} aria-hidden="true">
              <EstimateMark />
              <span>{estimated}</span>
            </Row>
          )}
          {about !== undefined && (
            <p id={aboutId} className={s.note()}>
              {about}
            </p>
          )}
        </Stack>
      )}
    </Stack>
  );
}

export type FinanceRowProps = {
  /** The row's head: its period, as the app formats it ("November 2026", "2026-W47"), or a provider's name. */
  head: string;
  /** A line under the head, muted: the period's dates ("Nov 16 – 22"), "So far" for the period of today. */
  caption?: string | undefined;
  /** Its cells, in the columns' order. */
  cells: readonly FinanceCell[];
  /**
   * It has the head of the row above (a provider's next category): the head is said to assistive technology alone,
   * and the row stands close under that one.
   */
  continued?: boolean | undefined;
  /** The head is code (a route, an action's ID): in the code's face, left to right. */
  code?: boolean | undefined;
  /** The ref of the row's head, for a table that grows under Show more (`useAddedFocus`). */
  itemRef?: RefCallback<HTMLElement> | undefined;
  /** Where the row leads (a month's detail): its head is the link, pressed anywhere on the row. */
  href?: string | undefined;
  /** The row is of what the screen shows (the month open above): marked, and no link. */
  current?: boolean | undefined;
  /** The row sums the rows above it, among others (a side's costs in a statement): strong, under a rule. */
  sums?: boolean | undefined;
  /** The row heads the rows under it and sums them (a category over its providers): strong, with no rule. */
  group?: boolean | undefined;
  /** The row belongs to the group above it (a provider under its category): its head set in. */
  nested?: boolean | undefined;
};

/**
 * The lines of a cell of figures: the lead (a figure a currency, or the converted sum), the bar, the amounts it
 * converted; on the row's lines where the table's amounts are converted (`fitted`).
 */
function CellFigures({ cell, fitted, start = false }: { cell: FinanceFigures; fitted: boolean; start?: boolean }) {
  const { estimated, converted, dense } = use(TableContext);
  const s = table();
  const sum = cell.converted;
  // Amounts in two currencies do not compare: a cell of them draws no bar, whatever its share.
  const barred = cell.share !== undefined && (sum !== undefined || cell.figures.length === 1);
  const bar = barred && (
    <FinanceCellLine at="bar" lines={fitted} className="">
      <ShareBar share={Math.min(1, Math.max(0, cell.share ?? 0))} />
    </FinanceCellLine>
  );
  const lead =
    sum !== undefined ? (
      <Row as="span" justify={start ? "start" : "end"} align="center" gap="hair">
        {cell.estimated === true && <EstimateMark />}
        {/* A sum alone is one line, ≈ with it. */}
        <span className={(sum.unconverted ?? []).length === 0 ? "whitespace-nowrap" : ""}>
          {sum.exact !== true && (
            <>
              <AboutMark />
              <Spoken>{`${converted?.about ?? ""} `}</Spoken>
            </>
          )}
          <Added amounts={[...(sum.shown === undefined ? [] : [sum.shown]), ...(sum.unconverted ?? [])]} />
          {cell.estimated === true && <Spoken>{` ${estimated}`}</Spoken>}
        </span>
      </Row>
    ) : (
      <Stack as="span" gap="hair">
        {cell.figures.map((figure) => {
          const shown = typeof figure === "string" ? figure : figure.shown;
          const marked = cell.estimated === true || (typeof figure !== "string" && figure.estimated === true);
          return (
            // Dense, the mark of an estimate goes over the amounts where the column has no room for both.
            <Row key={shown} as="span" justify={start ? "start" : "end"} align="center" gap="hair" wrap={dense}>
              {marked && <EstimateMark />}
              {/* Dense, a figure of several amounts breaks between them where its column has no room. */}
              {dense ? (
                <span className="tabular-nums">
                  {/* Each amount with its sign is never broken; the line breaks only between them. */}
                  {shown.split(" ").map((part, i) => (
                    <Fragment key={`${String(i)}${part}`}>
                      {i > 0 && " "}
                      <span className="whitespace-nowrap">{part}</span>
                    </Fragment>
                  ))}
                </span>
              ) : (
                <span className={s.figure()}>{shown}</span>
              )}
              {marked && <Spoken>{` ${estimated}`}</Spoken>}
            </Row>
          );
        })}
      </Stack>
    );
  // The amounts it converted, in their own currencies.
  const from = sum !== undefined && cell.figures.length > 0 && (
    <FinanceCellLine at="from" lines={fitted} className={s.from()}>
      <Spoken>{`${converted?.from ?? ""} `}</Spoken>
      <Added amounts={cell.figures.map((figure) => (typeof figure === "string" ? figure : figure.shown))} />
    </FinanceCellLine>
  );
  return fitted ? (
    // On the row's lines: the bars of a row on one line, under the longest of its sums.
    <>
      {lead}
      {bar}
      {from}
    </>
  ) : (
    <Stack as="span" gap="hair">
      {lead}
      {bar}
      {from}
    </Stack>
  );
}

/**
 * A row of a `FinanceTable`: its head, with a line under it; then its cells, a figure a currency, one under another,
 * a figure from an estimate with the estimate's glyph before it on its line, and their bar right under them; a cell of
 * converted amounts, their sum, its bar, then the amounts it converted. A row that leads somewhere (`href`) is one
 * link, its head's; the row of what the screen shows (`current`) is marked on the raised surface.
 */
export function FinanceRow({
  head,
  caption,
  cells,
  continued = false,
  code = false,
  itemRef,
  href,
  current = false,
  sums = false,
  group = false,
  nested = false,
}: FinanceRowProps) {
  const { columns, converted, inline, dense } = use(TableContext);
  const s = table();
  // Dense, a cell is its sum alone: no line of its own for a bar or the amounts it converted.
  const fitted = converted !== undefined && !dense;
  const total = use(TotalContext) || sums;
  const named = code ? (
    <CodeText>{head}</CodeText>
  ) : href !== undefined && !current ? (
    <Box reach as={<Link href={href} data-row-link="" dir="auto" className={s.rowLink()} />}>
      {head}
    </Box>
  ) : (
    <span dir="auto">{head}</span>
  );
  const held = (
    <>
      <FinancePlace at="head" role="rowheader" indent={nested} className={s.head()}>
        {continued ? (
          <Spoken>{head}</Spoken>
        ) : inline ? (
          // A short head over its line, so that the head's column stays as narrow as its words.
          <Stack as={<span ref={itemRef} />} gap="hair">
            {named}
            {caption !== undefined && <span className={s.caption()}>{caption}</span>}
          </Stack>
        ) : (
          // Its line on the head's own line where it fits, never beside a figure of the row's next currency.
          <Row as={<span ref={itemRef} />} wrap align="baseline" gapX="entry-caption">
            {named}
            {caption !== undefined && <span className={s.caption()}>{caption}</span>}
          </Row>
        )}
      </FinancePlace>
      {cells.map((cell, i) => {
        const figures = columns[i]?.figures === true;
        const key = columns[i]?.label ?? i;
        if (typeof cell === "string")
          return (
            <FinancePlace key={key} at={figures ? "figures" : "words"} role="cell" lines={fitted} className="">
              <span dir="auto">{cell}</span>
            </FinancePlace>
          );
        if ("words" in cell)
          return (
            <FinancePlace key={key} at={figures ? "figures" : "words"} role="cell" lines={fitted} className="">
              <Stack as="span" gap="hair">
                <span dir="auto">{cell.words}</span>
                <span className={s.cellNote()}>{cell.note}</span>
              </Stack>
            </FinancePlace>
          );
        return (
          <FinancePlace key={key} at={figures ? "figures" : "words"} role="cell" lines={fitted} className="">
            <CellFigures cell={cell} fitted={fitted} />
          </FinancePlace>
        );
      })}
    </>
  );
  const look = total
    ? s.total()
    : `${s.line()} ${group ? s.group() : ""} ${current ? s.current() : href === undefined ? "" : s.opens()}`;
  return (
    <FinanceLine
      role="row"
      continued={continued}
      tight={nested}
      total={total}
      opens={href !== undefined && !current && !total}
      className={look}
      {...(current ? { "aria-current": "true" as const } : {})}
    >
      {held}
    </FinanceLine>
  );
}
