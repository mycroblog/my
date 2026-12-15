// SPDX-License-Identifier: AGPL-3.0-only

// The month an address of the finance screens names, which their routes read with the page (month.tsx shows it).

/** `YYYY-MM` of a valid month, for an address; undefined for any other value. */
export function monthParam(value: unknown): string | undefined {
  if (typeof value !== "string" || !/^\d{4}-\d{2}$/.test(value)) return undefined;
  const m = Number(value.slice(5));
  return m >= 1 && m <= 12 ? value : undefined;
}
