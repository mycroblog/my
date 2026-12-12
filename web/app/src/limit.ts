// SPDX-License-Identifier: AGPL-3.0-only

// The wait for what a network, or a browser, may hold without an answer: the app goes on past its limit.

/** Waits until `work` is done, or failed, at most `ms`. */
export function atMost(ms: number, work: Promise<unknown>): Promise<void> {
  return new Promise((resolve) => {
    const timer = setTimeout(resolve, ms);
    const done = () => {
      clearTimeout(timer);
      resolve();
    };
    work.then(done, done);
  });
}
