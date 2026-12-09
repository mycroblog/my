// SPDX-License-Identifier: AGPL-3.0-only

// Try again of a read that failed, in the placeholder slot of a staff screen: from the press until the read ends, the
// failed state stays with its button busy; a read that fails again brings the button back to rest, pressable once
// more, however many times it fails. The slot itself is the design system's test; what a screen reads, its own.

import { describe, expect, onTestFinished, test } from "bun:test";
import { screen, waitFor, within } from "@testing-library/react";
import type { UserEvent } from "@testing-library/user-event";
import type { ReactNode } from "react";
import { DomainAllowsScreen } from "./staff/domains/allowed";
import { AdminDocumentScreen } from "./staff/documents";
import { fakeData, renderFeature, type FakeData } from "./test/feature";

/**
 * Draws `screen` on `data`. The server's answers reach it when they come, not inside an act() of the test, so React
 * is told so until the test ends, and a test waits for what it asserts.
 */
function drawn({ data }: FakeData, node: ReactNode): UserEvent {
  const environment = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean };
  const wrapped = environment.IS_REACT_ACT_ENVIRONMENT;
  environment.IS_REACT_ACT_ENVIRONMENT = false;
  onTestFinished(() => {
    if (wrapped === undefined) delete environment.IS_REACT_ACT_ENVIRONMENT;
    else environment.IS_REACT_ACT_ENVIRONMENT = wrapped;
  });
  return renderFeature(data, <main>{node}</main>);
}

/** The Try again of the failed state that says `failed`, once it is drawn. */
async function tryAgain(failed: string): Promise<HTMLElement> {
  const said = await screen.findByText(failed);
  const slot = said.closest("[role=alert]") ?? said.parentElement;
  if (!(slot instanceof HTMLElement)) throw new Error(`no slot around "${failed}"`);
  return within(slot).getByRole("button", { name: "Try again" });
}

describe("a read that fails again brings Try again back to rest", () => {
  test("the staff's list (ReadPlaceholder): busy while it reads again, at rest when it failed again, then the list", async () => {
    const on = fakeData();
    on.fake.script("GET /admin/domain_allows", { times: 1, fail: 500 });
    const user = drawn(on, <DomainAllowsScreen onBack={() => undefined} />);
    const failed = "The allowed domains could not be loaded.";

    const again = on.fake.script("GET /admin/domain_allows", { times: 1, fail: 500, hold: "request" });
    await user.click(await tryAgain(failed));
    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Try again" }).getAttribute("aria-busy")).toBe("true");
    });
    // The failed state stays while the read runs: no skeletons come back.
    expect(screen.getByText(failed)).toBeDefined();
    expect(screen.queryByRole("status", { name: "Loading the allowed domains…" })).toBeNull();

    again.release();
    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Try again" }).getAttribute("aria-busy")).toBeNull();
    });
    expect(screen.getByText(failed)).toBeDefined();

    await user.click(screen.getByRole("button", { name: "Try again" }));
    await waitFor(() => {
      expect(screen.queryByText(failed)).toBeNull();
    });
    expect(screen.queryAllByRole("button", { name: "Try again" })).toHaveLength(0);
  });

  test("a settings screen's read (useRetrying): the same, on a read that fails twice in a row", async () => {
    const on = fakeData();
    on.fake.script("GET /admin/settings", { times: 1, fail: 500 });
    const user = drawn(on, <AdminDocumentScreen path="terms" go={() => undefined} />);
    const failed = "The settings could not be loaded.";

    const again = on.fake.script("GET /admin/settings", { times: 1, fail: 500, hold: "request" });
    await user.click(await tryAgain(failed));
    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Try again" }).getAttribute("aria-busy")).toBe("true");
    });
    expect(screen.getByText(failed)).toBeDefined();

    again.release();
    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Try again" }).getAttribute("aria-busy")).toBeNull();
    });
    expect(screen.getByText(failed)).toBeDefined();
  });
});
