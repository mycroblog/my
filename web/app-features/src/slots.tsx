// SPDX-License-Identifier: AGPL-3.0-only

// A message of a catalog with parts drawn by React in its arguments' places (an account's name, a relative time),
// so that the words around them keep the order of the reader's language.

import { Fragment, type ReactNode } from "react";

// The first of the characters no text holds (the private use area), each standing for a part drawn by React inside a
// formatted string.
const firstSlot = 0xe000;
const slotPattern = /([\u{E000}-\u{F8FF}])/u;

/**
 * The string `id` with `values`, and each of `parts` drawn by React in its argument's place, read with `t` from the
 * catalog of any package.
 */
export function formatParts<Id extends string>(
  t: (id: Id, values?: Readonly<Record<string, string | number>>) => string,
  id: Id,
  values: Readonly<Record<string, string | number>>,
  parts: Readonly<Record<string, ReactNode>>,
): ReactNode {
  const names = Object.keys(parts);
  const slots = Object.fromEntries(names.map((name, i) => [name, String.fromCodePoint(firstSlot + i)]));
  return t(id, { ...values, ...slots })
    .split(slotPattern)
    .map((piece, i) => {
      if (i % 2 === 0) return piece;
      const name = names[(piece.codePointAt(0) ?? firstSlot) - firstSlot] ?? "";
      return <Fragment key={i}>{parts[name]}</Fragment>;
    });
}
