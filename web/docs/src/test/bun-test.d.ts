// SPDX-License-Identifier: AGPL-3.0-only

// The one part of Bun's own test module the site's tests use (src/landing.test.ts): the site is type-checked without
// Bun's types, and its other tests are written against node:test.
declare module "bun:test" {
  export const mock: {
    /** Gives what `factory` returns to every import of `specifier` that follows. */
    module(specifier: string, factory: () => object): void;
  };
}
