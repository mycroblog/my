// SPDX-License-Identifier: AGPL-3.0-only

// A screen fetched as a chunk of its own: its code is fetched once, shows at once when the route waited for it, and a
// fetch that failed is the screen's to throw until the next opening fetches again.

import { afterEach, expect, spyOn, test } from "bun:test";
import { act, cleanup, render, screen } from "@testing-library/react";
import { Component, Suspense, type ReactNode } from "react";
import { screenChunk } from "./screen-chunk";

afterEach(cleanup);

const Hello = ({ name }: { name: string }) => <p>Hello {name}</p>;

/** Shows the message of what its children throw. */
class Caught extends Component<{ children: ReactNode }, { message?: string }> {
  override state: { message?: string } = {};
  static getDerivedStateFromError(error: Error) {
    return { message: error.message };
  }
  override render() {
    return this.state.message === undefined ? this.props.children : <p>Failed: {this.state.message}</p>;
  }
}

test("a screen whose code was waited for shows at once, and its code is fetched once", async () => {
  let fetches = 0;
  const Screen = screenChunk(() => {
    fetches++;
    return Promise.resolve(Hello);
  });
  await Promise.all([Screen.load(), Screen.load()]);
  expect(Screen.load()).toBeUndefined();
  render(<Screen name="Ada" />);
  expect(screen.getByText("Hello Ada")).toBeTruthy();
  expect(fetches).toBe(1);
});

test("a screen that nothing waited for fetches its code and shows once it came", async () => {
  const Screen = screenChunk(() => Promise.resolve(Hello));
  await act(async () => {
    render(
      <Suspense fallback={<p>Waiting</p>}>
        <Screen name="Ada" />
      </Suspense>,
    );
    await Promise.resolve();
  });
  expect(await screen.findByText("Hello Ada")).toBeTruthy();
});

test("a fetch that failed is thrown by the screen, and the next load fetches again", async () => {
  const quiet = spyOn(console, "error").mockImplementation(() => undefined);
  try {
    let fetches = 0;
    const Screen = screenChunk(() => {
      fetches++;
      return fetches === 1 ? Promise.reject(new Error("no network")) : Promise.resolve(Hello);
    });
    // The route that waits is not refused: the screen says what failed.
    await Screen.load();
    render(
      <Caught>
        <Screen name="Ada" />
      </Caught>,
    );
    expect(screen.getByText("Failed: no network")).toBeTruthy();
    expect(fetches).toBe(1);
    cleanup();

    await Screen.load();
    render(<Screen name="Ada" />);
    expect(screen.getByText("Hello Ada")).toBeTruthy();
    expect(fetches).toBe(2);
  } finally {
    quiet.mockRestore();
  }
});
