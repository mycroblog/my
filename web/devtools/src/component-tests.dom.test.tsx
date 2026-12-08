// SPDX-License-Identifier: AGPL-3.0-only

import { expect, test } from "bun:test";
import { render, screen } from "@testing-library/react";

/** The message of the failure of `check`. */
function failureOf(check: () => void): string {
  try {
    check();
  } catch (e) {
    return e instanceof Error ? e.message : String(e);
  }
  throw new Error("test: the check did not fail");
}

test("a node a failed expectation prints is its markup, not the objects it reaches", () => {
  render(
    <div role="dialog" aria-label="Edit post">
      <button type="button">Save</button>
    </div>,
  );
  const dialog = screen.getByRole("dialog");

  const message = failureOf(() => {
    expect(dialog).toBeNull();
  });

  expect(message).toContain('<div role="dialog" aria-label="Edit post"><button type="button">Save</button></div>');
  expect(message).not.toContain("__reactFiber");
});

test("a long node is cut short", () => {
  render(<p>{"word ".repeat(1000)}</p>);
  const message = failureOf(() => {
    expect(screen.getByText(/^word/)).toBeNull();
  });

  expect(message).toContain("…");
  expect(message.length).toBeLessThan(2500);
});
